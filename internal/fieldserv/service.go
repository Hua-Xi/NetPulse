package fieldserv

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"netpulse/internal/switchcli"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Config struct {
	SingleClient bool   `json:"singleClient,omitempty"`
	Code         string `json:"code,omitempty"`
	Interface    int    `json:"interface,omitempty"`
	CompareDNS   bool   `json:"compareDNS,omitempty"`
	Kind         string `json:"kind"`
	Listen       string `json:"listen"`
	Root         string `json:"root"`
}
type Entry struct {
	Sequence uint64 `json:"sequence"`
	Time     string `json:"time"`
	Level    string `json:"level"`
	Peer     string `json:"peer"`
	Text     string `json:"text"`
}
type State struct {
	Kind      string  `json:"kind"`
	Address   string  `json:"address"`
	URL       string  `json:"url"`
	Downloads int     `json:"downloads"`
	Logs      []Entry `json:"logs"`
}
type Service struct {
	onAlert       func(context.Context, string) error
	sequence      uint64
	head          int
	mu            sync.Mutex
	state         State
	root          *root
	cancel        context.CancelFunc
	done          chan struct{}
	token, cookie string
	claimed       bool
	singleClient  bool
	slots         chan struct{}
}

func random() (string, error) {
	b := make([]byte, 24)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.state
	v.Logs = make([]Entry, 0, len(s.state.Logs))
	v.Logs = append(v.Logs, s.state.Logs[s.head:]...)
	v.Logs = append(v.Logs, s.state.Logs[:s.head]...)
	return v
}
func (s *Service) log(level, peer, msg string, download bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	entry := Entry{s.sequence, time.Now().Format(time.RFC3339), level, peer, msg}
	if len(s.state.Logs) < 500 {
		s.state.Logs = append(s.state.Logs, entry)
	} else {
		s.state.Logs[s.head] = entry
		s.head = (s.head + 1) % len(s.state.Logs)
	}
	if download {
		s.state.Downloads++
	}
}
func (s *Service) Close()                { s.cancel(); <-s.done }
func (s *Service) Done() <-chan struct{} { return s.done }
func Start(parent context.Context, c Config) (*Service, error) {
	return StartWithAlerts(parent, c, nil)
}
func StartWithAlerts(parent context.Context, c Config, alert func(context.Context, string) error) (*Service, error) {
	defaults := map[string]string{"http": "127.0.0.1:8080", "syslog": "127.0.0.1:514", "ntp": "127.0.0.1:123", "arp": "", "tftp": "127.0.0.1:69"}
	addr, ok := defaults[c.Kind]
	if !ok {
		return nil, errors.New("未知服务类型")
	}
	if c.Listen != "" {
		addr = c.Listen
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Service{singleClient: c.SingleClient, onAlert: alert, cancel: cancel, done: make(chan struct{}), slots: make(chan struct{}, 8), state: State{Kind: c.Kind}}
	failed := true
	defer func() {
		if failed {
			cancel()
			if s.root != nil {
				s.root.dir.Close()
			}
		}
	}()
	var err error
	if c.Kind == "http" || c.Kind == "tftp" {
		s.root, err = openRoot(c.Root)
		if err != nil {
			return nil, err
		}
	}
	var run func()
	if c.Kind == "http" {
		s.token, err = shortCode(c.Code)
		if err != nil {
			return nil, err
		}
		s.cookie, err = random()
		if err != nil {
			return nil, err
		}
		ln, e := net.Listen("tcp", addr)
		if e != nil {
			return nil, e
		}
		s.state.Address = ln.Addr().String()
		host, port, _ := net.SplitHostPort(s.state.Address)
		if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
			ln.Close()
			return nil, errors.New("HTTP 共享请选择具体网卡 IP 或 127.0.0.1，以便生成可用链接")
		}
		s.state.URL = "http://" + net.JoinHostPort(host, port) + "/" + s.token
		srv := &http.Server{Handler: http.HandlerFunc(s.http), ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 20 * time.Second, WriteTimeout: 10 * time.Minute, MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return ctx }}
		run = func() {
			var handlers sync.WaitGroup
			var gate sync.Mutex
			closing := false
			handler := srv.Handler
			srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gate.Lock()
				if closing {
					gate.Unlock()
					return
				}
				handlers.Add(1)
				gate.Unlock()
				defer handlers.Done()
				handler.ServeHTTP(w, r)
			})
			stopped := make(chan struct{})
			go func() { <-ctx.Done(); srv.Close(); close(stopped) }()
			_ = srv.Serve(ln)
			cancel()
			<-stopped
			gate.Lock()
			closing = true
			gate.Unlock()
			handlers.Wait()
		}
	} else if c.Kind == "arp" {
		gateways, e := guardGateways(c.Interface)
		if e != nil {
			return nil, e
		}
		s.state.Address = fmt.Sprintf("网卡 #%d", c.Interface)
		if nic, err := net.InterfaceByIndex(c.Interface); err == nil {
			s.state.Address = nic.Name
		}
		run = func() { s.watchGateway(ctx, c, gateways) }
	} else {
		local, e := net.ResolveUDPAddr("udp", addr)
		if e != nil {
			return nil, e
		}
		sock, e := net.ListenUDP("udp", local)
		if e != nil {
			if c.Kind == "ntp" {
				if local.Port == 123 && ntpPortUnavailable(e) {
					return nil, errors.New("123 端口已被 Windows 系统时间服务占用或缺少权限，可右键以管理员身份运行，或改用 1123 端口测试")
				}
				return nil, fmt.Errorf("无法监听校时端口，请检查端口占用、选择其他端口或使用管理员权限：%w", e)
			}
			return nil, e
		}
		s.state.Address = sock.LocalAddr().String()
		run = func() {
			stop := context.AfterFunc(ctx, func() { sock.Close() })
			defer stop()
			defer sock.Close()
			if c.Kind == "tftp" {
				s.serveTFTP(ctx, sock)
			} else if c.Kind == "ntp" {
				s.serveNTP(ctx, sock)
			} else {
				s.syslog(ctx, sock)
			}
		}
	}
	failed = false
	go func() {
		defer close(s.done)
		defer cancel()
		if s.root != nil {
			defer s.root.dir.Close()
		}
		run()
	}()
	return s, nil
}

var riskySyslog = regexp.MustCompile(`(?i)loop(back)?[-_ ]?(detect|storm)|MFLPVLANALARM|LINK(?:/3/|-3-)UPDOWN.*\bdown\b|auth(entication)?[-_ ]?fail|login[-_ ]?fail|flap(ping)?|环路告警|端口闪断|认证失败`)

func (s *Service) syslog(ctx context.Context, sock *net.UDPConn) {
	b := make([]byte, 8192)
	for ctx.Err() == nil {
		n, peer, e := sock.ReadFromUDP(b)
		if e != nil {
			return
		}
		msg := strings.ToValidUTF8(string(b[:n]), "�")
		level := "Info"
		if strings.HasPrefix(msg, "<") {
			if i := strings.IndexByte(msg, '>'); i > 1 && i <= 4 {
				pri, e := strconv.Atoi(msg[1:i])
				if e == nil && pri >= 0 && pri <= 191 {
					switch sev := pri % 8; {
					case sev <= 3:
						level = "Error"
					case sev == 4:
						level = "Warn"
					}
					msg = msg[i+1:]
				}
			}
		}
		msg = strings.Map(func(r rune) rune {
			if r < 32 {
				return ' '
			}
			return r
		}, msg)
		if tr := switchcli.TranslateLog(msg); tr.Matched {
			msg += " · " + tr.Title + "。" + tr.Action
		}
		if riskySyslog.MatchString(msg) {
			level = "Error"
		}
		s.log(level, peer.String(), msg, false)
	}
}
func Text(rows []Entry) string {
	var b strings.Builder
	for _, e := range rows {
		fmt.Fprintf(&b, "%s [%s] %s %s\n", e.Time, e.Level, e.Peer, e.Text)
	}
	return b.String()
}

func ntpPortUnavailable(err error) bool {
	// Winsock returns WSAEACCES or WSAEADDRINUSE for conflicting UDP bindings.
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EADDRINUSE) || errors.Is(err, syscall.Errno(10013)) || errors.Is(err, syscall.Errno(10048))
}
