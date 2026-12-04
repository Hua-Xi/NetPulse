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
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Request struct {
	emitPacket func([]byte) error
	NIC        string `json:"nic,omitempty"`
	CIDR       string `json:"cidr,omitempty"`
	TargetIP   string `json:"targetIP,omitempty"`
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
	lifecycle sync.Mutex
	mu        sync.Mutex
	child     *process
	retiring  *process
}

func suCandidates() []string {
	if runtime.GOOS != "android" {
		if runtime.GOOS != "linux" {
			return nil
		}
		if _, err := os.Stat("/system/bin/app_process"); err != nil {
			return nil
		}
	}
	paths := []string{"/system/xbin/su", "/su/bin/su", "/sbin/su", "/vendor/bin/su", "/system/bin/su"}
	if path, err := exec.LookPath("su"); err == nil {
		paths = append(paths, path)
	}
	var candidates []string
	seen := map[string]bool{}
	for _, path := range paths {
		if !filepath.IsAbs(path) || seen[path] {
			continue
		}
		seen[path] = true
		if st, err := os.Stat(path); err == nil && st.Mode().IsRegular() {
			candidates = append(candidates, path)
		}
	}
	return candidates
}

var ErrBusy = errors.New("已有 Root 检测在进行")

func Available() bool { return len(suCandidates()) != 0 }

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
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	if s.Status() {
		return nil
	}
	s.mu.Lock()
	retiring := s.retiring
	s.mu.Unlock()
	if !waitHelper(retiring) {
		return errors.New("上一轮 Root 助手正在清理，请稍后重试")
	}
	candidates := suCandidates()
	if len(candidates) == 0 {
		return errors.New("这台 Android 设备找不到 su")
	}
	path, err := os.Executable()
	if err != nil {
		return err
	}
	p, err := connectSU(ctx, candidates, path, launchHelper)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.child, s.retiring = p, nil
	s.mu.Unlock()
	return nil
}

func connectSU(ctx context.Context, candidates []string, helper string, launch func(context.Context, string, ...string) (*process, error)) (*process, error) {
	command := "exec '" + strings.ReplaceAll(helper, "'", "'\\''") + "' -root-helper"
	var problems []string
	for _, path := range candidates {
		var reasons []string
		for _, args := range [][]string{{"-c", command}, {"0", "sh", "-c", command}} {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
			p, err := launch(attempt, path, args...)
			cancel()
			if err == nil {
				return p, nil
			}
			if errors.Is(err, syscall.ENOEXEC) {
				reasons = append(reasons, "可执行格式不兼容（exec format error）")
				break
			}
			reasons = append(reasons, args[0]+" 方式："+err.Error())
		}
		problems = append(problems, path+"（"+strings.Join(reasons, "；")+"）")
	}
	return nil, fmt.Errorf("未能建立 Root 通道。已尝试 %s", strings.Join(problems, "、"))
}

func launchHelper(ctx context.Context, path string, args ...string) (*process, error) {
	// The attempt context bounds the handshake only. A verified helper remains
	// active until the supervisor closes its pipes.
	cmd := exec.Command(path, args...)
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	p := &process{input: input, output: json.NewDecoder(output), reader: output, done: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(p.done) }()
	raw, err := p.exchange(ctx, Request{Action: "ping"}, nil)
	if err == nil {
		var ready struct{ OK bool }
		if json.Unmarshal(raw, &ready) == nil && ready.OK && ctx.Err() == nil {
			return p, nil
		}
		err = errors.New("Root 助手未返回有效握手")
	}
	input.Close()
	output.Close()
	_ = cmd.Process.Kill()
	if errors.Is(err, io.EOF) {
		err = errors.New("su 已退出，未授予权限或不支持此参数")
	}
	if errors.Is(err, context.DeadlineExceeded) {
		err = errors.New("等待 su 授权或握手超时")
	}
	return nil, err
}

func (s *Supervisor) stop(p *process) {
	s.mu.Lock()
	if s.child == p {
		s.child, s.retiring = nil, p
		_ = p.input.Close()
		if p.reader != nil {
			_ = p.reader.Close()
		}
	}
	s.mu.Unlock()
}

func waitHelper(p *process) bool {
	if p == nil {
		return true
	}
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	select {
	case <-p.done:
		return true
	case <-timer.C:
		return false
	}
}

func (s *Supervisor) Close() {
	s.lifecycle.Lock()
	defer s.lifecycle.Unlock()
	s.mu.Lock()
	p := s.child
	if p == nil {
		p = s.retiring
	}
	s.mu.Unlock()
	if p != nil {
		s.stop(p)
		waitHelper(p)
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
		return nil, ErrBusy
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
	return serve(in, out, &aliasSession{snapshot: aliasInterfaces, change: changeAlias})
}

func serve(in io.Reader, out io.Writer, aliases *aliasSession) (resultErr error) {
	defer func() { resultErr = errors.Join(resultErr, aliases.clear()) }()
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
			switch q.Action {
			case "list_aliases", "add_alias", "del_alias", "clear_aliases":
				result, err = aliases.run(q)
			default:
				result, err = runProbe(ctx, q)
			}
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
