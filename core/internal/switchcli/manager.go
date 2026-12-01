// Package switchcli serves operator-initiated, line-oriented device consoles.
package switchcli

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"
)

const historySize = 64 << 10
const idleTimeout = 5 * time.Minute

type session struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	conn    net.Conn
	writer  io.Writer
	history []byte
	end     int64
	closed  bool
	vendor  string
}

func (s *session) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	size := len(p)
	s.end += int64(size)
	if size >= historySize {
		s.history = append(s.history[:0], p[size-historySize:]...)
	} else {
		if n := len(s.history) + size - historySize; n > 0 {
			copy(s.history, s.history[n:])
			s.history = s.history[:len(s.history)-n]
		}
		s.history = append(s.history, p...)
	}
	if s.vendor == "" || s.vendor == "h3c" {
		s.vendor = Detect(string(s.history))
	}
	return size, nil
}
func (s *session) finish() {
	s.conn.Close()
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}
func (s *session) send(line string) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	s.conn.SetWriteDeadline(time.Now().Add(6 * time.Second))
	defer s.conn.SetWriteDeadline(time.Time{})
	_, err := io.WriteString(s.writer, line+"\r")
	if err != nil {
		s.finish()
		return errors.New("设备连接已断开")
	}
	return nil
}

type grant struct {
	digest [32]byte
	until  time.Time
}
type active struct {
	s    *session
	last time.Time
}
type Resolver func(context.Context, string) ([]net.IPAddr, error)

type Manager struct {
	resolve Resolver
	mu      sync.Mutex
	dir     string
	live    map[string]active
	grants  map[string]grant
	opening int
	timer   *time.Timer
}

func New(dir string) *Manager {
	return &Manager{dir: dir, live: map[string]active{}, grants: map[string]grant{}}
}

// SetResolver supplies the current network's DNS servers on Android.
func (m *Manager) SetResolver(r Resolver) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.resolve = r
}

func (m *Manager) dial(ctx context.Context, host string, port int) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	m.mu.Lock()
	resolve := m.resolve
	m.mu.Unlock()
	portText := strconv.Itoa(port)
	var dialer net.Dialer
	if resolve == nil || net.ParseIP(host) != nil {
		return dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, portText))
	}
	addrs, err := resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	deadline, _ := ctx.Deadline()
	for i, addr := range addrs {
		// Reserve time for subsequent A/AAAA results when a network cannot route the first.
		timeout := time.Until(deadline) / time.Duration(len(addrs)-i)
		attempt, stop := context.WithTimeout(ctx, timeout)
		c, e := dialer.DialContext(attempt, "tcp", net.JoinHostPort(addr.String(), portText))
		stop()
		if e == nil {
			return c, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		err = e
	}
	if err == nil {
		err = errors.New("设备域名没有返回地址")
	}
	return nil, err
}

func id() string {
	b := make([]byte, 24)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// Grants bind confirmation to the exact operation and expire even when the UI is gone.
func (m *Manager) approveLocked(scope, supplied string) (string, bool) {
	now := time.Now()
	for k, g := range m.grants {
		if !g.until.After(now) {
			delete(m.grants, k)
		}
	}
	sum := sha256.Sum256([]byte(scope))
	if g, ok := m.grants[supplied]; ok {
		delete(m.grants, supplied)
		if g.digest == sum {
			return "", true
		}
	}
	if len(m.grants) >= 128 {
		return "", false
	}
	k := id()
	m.grants[k] = grant{sum, now.Add(90 * time.Second)}
	return k, false
}
func (m *Manager) reap() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, v := range m.live {
		if time.Since(v.last) >= idleTimeout {
			v.s.finish()
			delete(m.live, k)
		}
	}
	m.timer = nil
	if len(m.live) > 0 {
		m.timer = time.AfterFunc(time.Minute, m.reap)
	}
}

type input struct {
	Kind, Host, User, Password, Fingerprint, Ticket, Session, Line, Vendor, PortName, Sample, Config string
	Port                                                                                             int
	Cursor                                                                                           int64
}
type response struct {
	Allowed     bool   `json:"allowed,omitempty"`
	Session     string `json:"session,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Ticket      string `json:"ticket,omitempty"`
	Confirm     bool   `json:"confirm,omitempty"`
	Text        string `json:"text,omitempty"`
	Cursor      int64  `json:"cursor,omitempty"`
	Closed      bool   `json:"closed,omitempty"`
	Truncated   bool   `json:"truncated,omitempty"`
	Vendor      string `json:"vendor,omitempty"`
	Command     string `json:"command,omitempty"`
	Result      string `json:"result,omitempty"`
}

func challenge(k string) (response, error) {
	if k == "" {
		return response{}, errors.New("待确认操作过多，请稍后重试")
	}
	return response{Confirm: true, Ticket: k}, nil
}

var hostName = regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)*[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$`)

func (m *Manager) open(ctx context.Context, a input) (response, error) {
	if a.Kind != "ssh" && a.Kind != "telnet" {
		return response{}, errors.New("请选择 SSH 或 Telnet")
	}
	host := strings.ToLower(strings.TrimSpace(a.Host))
	if len(host) > 253 || (net.ParseIP(host) == nil && !hostName.MatchString(host)) || a.Port < 1 || a.Port > 65535 {
		return response{}, errors.New("设备地址或端口无效")
	}
	if a.Kind == "ssh" && (a.User == "" || len(a.User) > 128 || len(a.Password) > 2048) {
		return response{}, errors.New("请核对 SSH 用户名和密码")
	}
	m.mu.Lock()
	if len(m.live)+m.opening >= 6 {
		m.mu.Unlock()
		return response{}, errors.New("请先关闭一个终端再连接")
	}
	m.opening++
	m.mu.Unlock()
	defer func() { m.mu.Lock(); m.opening--; m.mu.Unlock() }()
	target := net.JoinHostPort(host, strconv.Itoa(a.Port))
	conn, err := m.dial(ctx, host, a.Port)
	if err != nil {
		return response{}, errors.New("无法连接设备，请检查地址、端口和当前网络")
	}
	s := &session{conn: conn}
	if a.Kind == "ssh" {
		conn.SetDeadline(time.Now().Add(12 * time.Second))
		var prompt response
		var keyErr error
		config := &ssh.ClientConfig{User: a.User, Auth: []ssh.AuthMethod{ssh.Password(a.Password)}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fp := ssh.FingerprintSHA256(key)
			prompt, keyErr = m.hostKey(target, fp, a)
			if keyErr != nil {
				return keyErr
			}
			if prompt.Confirm {
				return errors.New("等待核对指纹")
			}
			return nil
		}}
		c, channels, requests, err := ssh.NewClientConn(conn, target, config)
		if err != nil {
			conn.Close()
			if keyErr != nil {
				return response{}, keyErr
			}
			if prompt.Confirm {
				return prompt, nil
			}
			return response{}, errors.New("SSH 握手或认证失败，请核对账号和设备支持的算法")
		}
		client := ssh.NewClient(c, channels, requests)
		channel, e := client.NewSession()
		if e == nil {
			s.writer, e = channel.StdinPipe()
		}
		if e == nil {
			channel.Stdout = s
			channel.Stderr = s
			e = channel.RequestPty("vt100", 24, 100, ssh.TerminalModes{ssh.ECHO: 1})
		}
		if e == nil {
			e = channel.Shell()
		}
		if e != nil {
			client.Close()
			return response{}, errors.New("设备未开放交互终端")
		}
		conn.SetDeadline(time.Time{})
		go func() { channel.Wait(); s.finish() }()
	} else {
		s.writer = &telnetWriter{conn: conn}
		go func() { readTelnet(conn, s); s.finish() }()
	}
	key := id()
	m.mu.Lock()
	m.live[key] = active{s, time.Now()}
	if m.timer == nil {
		m.timer = time.AfterFunc(time.Minute, m.reap)
	}
	m.mu.Unlock()
	return response{Session: key}, nil
}
func (m *Manager) hostKey(target, fp string, a input) (response, error) {
	// Serialise first-use writes and reject a changed key before any password is sent.
	m.mu.Lock()
	defer m.mu.Unlock()
	path := filepath.Join(m.dir, "ssh-known-hosts.json")
	data, err := os.ReadFile(path)
	known := map[string]string{}
	if err != nil && !errors.Is(err, os.ErrNotExist) || err == nil && (json.Unmarshal(data, &known) != nil || known == nil) {
		return response{}, errors.New("无法读取本机 SSH 指纹记录")
	}
	saved := known[target]
	if saved != "" {
		if saved != fp {
			return response{}, errors.New("设备 SSH 指纹已改变，请通过独立渠道核对设备身份")
		}
		return response{}, nil
	}
	scope := "host\x00" + target + "\x00" + fp
	if a.Fingerprint != fp {
		a.Ticket = ""
	}
	k, ok := m.approveLocked(scope, a.Ticket)
	if !ok {
		p, e := challenge(k)
		p.Fingerprint = fp
		return p, e
	}
	known[target] = fp
	data, err = json.Marshal(known)
	if err != nil {
		return response{}, err
	}
	if m.dir == "" {
		return response{}, errors.New("未配置应用私有数据目录")
	}
	if e := os.MkdirAll(m.dir, 0700); e != nil {
		return response{}, errors.New("无法创建指纹目录")
	}
	f, e := os.CreateTemp(m.dir, ".ssh-hosts-*")
	if e != nil {
		return response{}, errors.New("无法保存 SSH 指纹")
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil || closeErr != nil || os.Rename(f.Name(), path) != nil {
		return response{}, errors.New("无法保存 SSH 指纹")
	}
	return response{}, nil
}
func (m *Manager) Handle(r *http.Request, path string) (any, error) {
	var a input
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(&a); e != nil {
		return nil, e
	}
	if d.Decode(new(any)) != io.EOF {
		return nil, errors.New("请求中含多余数据")
	}
	switch path {
	case "switch/open":
		return m.open(r.Context(), a)
	case "switch/ai-plan":
		lines, err := ConfigLines(a.Vendor, a.Config)
		return map[string][]string{"lines": lines}, err
	case "switch/detect":
		return response{Vendor: Detect(a.Sample)}, nil
	case "switch/tdr":
		return planTDR(a.Vendor, a.PortName, a.Sample)
	case "switch/guard":
		if !strings.HasPrefix(a.Session, "usb:") || len(a.Session) > 180 {
			return nil, errors.New("串口会话无效")
		}
		res, err := m.guard(a)
		if err != nil || res.Confirm {
			return res, err
		}
		return response{Allowed: true}, nil
	}
	m.mu.Lock()
	v, ok := m.live[a.Session]
	if ok {
		if path == "switch/close" {
			delete(m.live, a.Session)
		} else {
			v.last = time.Now()
			m.live[a.Session] = v
		}
	}
	m.mu.Unlock()
	if !ok {
		return nil, errors.New("终端已关闭或超时")
	}
	switch path {
	case "switch/close":
		v.s.finish()
		return response{Closed: true}, nil
	case "switch/poll":
		v.s.mu.Lock()
		defer v.s.mu.Unlock()
		start := v.s.end - int64(len(v.s.history))
		truncated := a.Cursor < start
		if truncated {
			a.Cursor = start
		}
		if a.Cursor > v.s.end {
			return nil, errors.New("终端读取位置无效")
		}
		out := v.s.history[a.Cursor-start:]
		// Keep an incomplete trailing UTF-8 character for the next poll.
		n := len(out)
		if !v.s.closed {
			i := n - 1
			for i >= 0 && n-i <= 4 && !utf8.RuneStart(out[i]) {
				i--
			}
			if i >= 0 && !utf8.FullRune(out[i:]) {
				n = i
			}
		}
		return response{Text: string(out[:n]), Cursor: a.Cursor + int64(n), Closed: v.s.closed, Vendor: v.s.vendor, Truncated: truncated}, nil
	case "switch/write":
		res, e := m.guard(a)
		if e != nil || res.Confirm {
			return res, e
		}
		return response{}, v.s.send(a.Line)
	}
	return nil, errors.New("没有该终端接口")
}

var readCommand = regexp.MustCompile(`^(?:(?:show|display) (?:version|interface(?:s)?|vlan|clock|ip interface|lldp neighbor(?:s)?|cable-diagnostics)(?: [a-z0-9/._:-]+)*|\?)$`)

func (m *Manager) guard(a input) (response, error) {
	if !utf8.ValidString(a.Line) || len(a.Line) > 1024 || strings.IndexFunc(a.Line, unicode.IsControl) >= 0 {
		return response{}, errors.New("一次只能发送一条完整命令，不支持控制字符")
	}
	normalized := strings.ToLower(strings.TrimSpace(a.Line))
	if readCommand.MatchString(normalized) {
		return response{}, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	k, ok := m.approveLocked(fmt.Sprintf("write\x00%s\x00%s", a.Session, a.Line), a.Ticket)
	if ok {
		return response{}, nil
	}
	return challenge(k)
}
