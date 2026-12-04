package rootprobe

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Request struct {
	emitPacket func([]byte) error
	Action     string `json:"action"`
	HealthOnly bool   `json:"healthOnly,omitempty"`
	Adapter    string `json:"adapter,omitempty"`
	Source     string `json:"source,omitempty"`
	Target     string `json:"target,omitempty"`
	Seconds    int    `json:"seconds,omitempty"`
	Sweeps     int    `json:"sweeps,omitempty"`
	MaxHops    int    `json:"maxHops,omitempty"`
	Continuous bool   `json:"continuous,omitempty"`
	Capture    bool   `json:"capture,omitempty"`
	Name       string `json:"name,omitempty"`
	Data       []byte `json:"data,omitempty"`
}

type reply struct {
	Block  *encryptedBlock `json:"capture,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type process struct {
	input  io.WriteCloser
	reader io.Closer
	output *json.Decoder
	done   chan struct{}
	call   sync.Mutex
}

type Supervisor struct {
	mu    sync.Mutex
	child *process
}

func Available() bool {
	if runtime.GOOS != "android" {
		if runtime.GOOS != "linux" {
			return false
		}
		if _, err := os.Stat("/system/bin/app_process"); err != nil {
			return false
		}
	}
	if _, err := exec.LookPath("su"); err == nil {
		return true
	}
	return false
}

func (s *Supervisor) Status() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.child == nil {
		return false
	}
	select {
	case <-s.child.done:
		s.child = nil
		return false
	default:
		return true
	}
}

func (s *Supervisor) Enable(ctx context.Context) error {
	if !Available() {
		return errors.New("这台 Android 设备找不到 su")
	}
	if s.Status() {
		return nil
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command("su", "-c", "exec '"+strings.ReplaceAll(path, "'", "'\\''")+"' -root-helper")
	input, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return err
	}
	p := &process{input: input, output: json.NewDecoder(output), reader: output, done: make(chan struct{})}
	p.call.Lock()
	go func() { _ = cmd.Wait(); close(p.done) }()
	s.mu.Lock()
	if s.child != nil {
		s.mu.Unlock()
		p.call.Unlock()
		input.Close()
		return errors.New("Root 正在启动，请稍后查看状态")
	}
	s.child = p
	s.mu.Unlock()
	defer p.call.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if _, err := p.exchange(ctx, Request{Action: "ping"}, nil); err != nil {
		s.stop(p)
		return fmt.Errorf("Root 启动失败，请检查 su 授权：%w", err)
	}
	return nil
}

func (s *Supervisor) stop(p *process) {
	s.mu.Lock()
	if s.child == p {
		s.child = nil
		_ = p.input.Close()
		if p.reader != nil {
			_ = p.reader.Close()
		}
	}
	s.mu.Unlock()
}

func (s *Supervisor) Close() {
	s.mu.Lock()
	p := s.child
	s.mu.Unlock()
	if p != nil {
		s.stop(p)
	}
}

func (s *Supervisor) Call(ctx context.Context, q Request) (json.RawMessage, error) {
	if !q.Capture {
		return s.call(ctx, q, nil)
	}
	// Keep the previous synchronous API available. The helper still emits only
	// encrypted blocks; rebuilding its legacy data field happens in the app UID.
	var data bytes.Buffer
	result, err := s.Capture(ctx, q, func(raw []byte) error {
		if data.Len()+len(raw) > 2<<20 {
			return errors.New("抓包过大")
		}
		_, err := data.Write(raw)
		return err
	})
	if err != nil {
		return nil, err
	}
	var body map[string]any
	if err = json.Unmarshal(result, &body); err != nil {
		return nil, err
	}
	body["data"] = data.Bytes()
	return json.Marshal(body)
}
func (s *Supervisor) call(ctx context.Context, q Request, rx *captureReceiver) (json.RawMessage, error) {
	s.mu.Lock()
	p := s.child
	s.mu.Unlock()
	if p == nil {
		return nil, errors.New("请先开启 Root 增强")
	}
	if !p.call.TryLock() {
		return nil, errors.New("已有 Root 检测在进行")
	}
	defer p.call.Unlock()
	result, err := p.exchange(ctx, q, rx)
	if err != nil && (rx != nil || ctx.Err() != nil || errors.Is(err, io.EOF)) {
		s.stop(p)
	}
	return result, err
}

func (p *process) exchange(ctx context.Context, q Request, rx *captureReceiver) (json.RawMessage, error) {
	type outcome struct {
		response reply
		err      error
	}
	out := make(chan outcome, 1)
	go func() {
		w := outcome{}
		cmd := helperCommand{Request: q}
		if rx != nil {
			cmd.CaptureKey = rx.key
		}
		if w.err = json.NewEncoder(p.input).Encode(cmd); w.err == nil {
			for {
				w.response = reply{}
				w.err = p.output.Decode(&w.response)
				if w.err != nil || w.response.Block == nil {
					break
				}
				if rx == nil {
					w.err = errors.New("意外的抓包消息")
					break
				}
				if w.err = rx.read(*w.response.Block); w.err != nil {
					break
				}
			}
		}
		out <- w
	}()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case w := <-out:
		if w.err != nil {
			return nil, w.err
		}
		if w.response.Error != "" {
			return nil, errors.New(w.response.Error)
		}
		return w.response.Result, nil
	}
}

// Serve stops on the parent pipe's EOF, including when the parent is killed.
func Serve(in io.Reader, out io.Writer) error {
	if os.Geteuid() != 0 {
		return errors.New("su 未授予 Root 权限")
	}
	incoming := make(chan []byte)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		defer close(incoming)
		defer cancel()
		scan := bufio.NewScanner(in)
		scan.Buffer(make([]byte, 4096), 24<<20)
		for scan.Scan() {
			select {
			case incoming <- append([]byte(nil), scan.Bytes()...):
			case <-ctx.Done():
				return
			}
		}
	}()
	encoder := json.NewEncoder(out)
	for raw := range incoming {
		var command helperCommand
		err := json.Unmarshal(raw, &command)
		q := command.Request
		if err == nil && q.Capture {
			a, e := captureCipher(command.CaptureKey)
			err = e
			var seq uint64
			if err == nil {
				q.emitPacket = func(raw []byte) error {
					block := encryptedBlock{Sequence: seq, Bytes: a.Seal(nil, blockNonce(seq), raw, nil)}
					seq++
					return encoder.Encode(reply{Block: &block})
				}
			}
		}
		var result any
		if err == nil {
			result, err = runProbe(ctx, q)
		}
		r := reply{}
		if err == nil {
			r.Result, err = json.Marshal(result)
		}
		if err != nil {
			r.Error = err.Error()
		}
		if ctx.Err() != nil {
			return nil
		}
		if err := encoder.Encode(r); err != nil {
			return err
		}
	}
	return nil
}

func runProbe(ctx context.Context, q Request) (any, error) {
	if q.Action == "ping" {
		return map[string]bool{"ok": true}, nil
	}
	switch q.Action {
	case "dhcp", "radar", "l2scan", "mtr", "tftp":
	default:
		return nil, errors.New("未知 Root 检测")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return platformProbe(ctx, q)
}
