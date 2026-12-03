package fieldserv

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

const MaxFile = 32 << 20

type ShareState struct {
	StartedAt int64  `json:"startedAt,omitempty"`
	Running   bool   `json:"running"`
	Name      string `json:"name"`
	Size      int    `json:"size"`
	URL       string `json:"url"`
	Expires   string `json:"expires,omitempty"`
}

type Service struct {
	mu         sync.Mutex
	upload     sync.Mutex
	closed     bool
	generation uint64
	file       []byte
	state      ShareState
	srv        *http.Server
	timer      *time.Timer
}

func (s *Service) Status() ShareState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	s.stopShare()
}

func (s *Service) stopShare() {
	s.generation++
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	if s.srv != nil {
		s.srv.Close()
		s.srv = nil
	}
	s.file = nil
	s.state = ShareState{}
}
func (s *Service) StopShare() { s.mu.Lock(); defer s.mu.Unlock(); s.stopShare() }
func (s *Service) File(name string, in io.Reader) (ShareState, error) {
	if !s.upload.TryLock() {
		return ShareState{}, errors.New("另一个文件正在读取")
	}
	defer s.upload.Unlock()
	if !utf8.ValidString(name) || strings.TrimSpace(name) == "" || len(name) > 240 || name == "." || name == ".." || strings.ContainsAny(name, "/\\:") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return ShareState{}, errors.New("所选文件名无效")
	}
	s.mu.Lock()
	generation := s.generation
	blocked := s.closed || s.srv != nil
	s.mu.Unlock()
	if blocked {
		return ShareState{}, errors.New("请先停止当前分享")
	}
	data, err := io.ReadAll(io.LimitReader(in, MaxFile+1))
	if err != nil {
		return ShareState{}, err
	}
	if len(data) > MaxFile {
		return ShareState{}, errors.New("单个文件最多 32 MiB")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.srv != nil || generation != s.generation {
		return ShareState{}, errors.New("选取已取消或已有分享")
	}
	s.file = data
	s.state = ShareState{Name: name, Size: len(data)}
	return s.state, nil
}

var shortPath = regexp.MustCompile(`^[a-zA-Z0-9]{1,16}$`)

func (s *Service) StartShare(p netip.Prefix, port, minutes int) (ShareState, error) {
	return s.StartShareAt(p, port, minutes, "")
}

func (s *Service) StartShareAt(p netip.Prefix, port, minutes int, code string, options ...bool) (ShareState, error) {
	if code != "" {
		code = strings.TrimPrefix(code, "/")
		if !shortPath.MatchString(code) {
			return ShareState{}, errors.New("短路径只能包含 1–16 位字母或数字")
		}
	}
	if port != 0 && (port < 1024 || port > 65535) {
		return ShareState{}, errors.New("端口须为 1024–65535，填 0 自动选择")
	}
	if minutes < 1 || minutes > 30 {
		return ShareState{}, errors.New("分享时长为 1–30 分钟")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.srv != nil || s.state.Name == "" {
		return ShareState{}, errors.New("请先选取一个文件并结束已有分享")
	}
	if code == "" {
		n, err := rand.Int(rand.Reader, big.NewInt(9000))
		if err != nil {
			return ShareState{}, err
		}
		code = strconv.Itoa(1000 + int(n.Int64()))
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(p.Addr().String(), strconv.Itoa(port)))
	if err != nil {
		return ShareState{}, errors.New("监听失败，请刷新网卡或更换端口")
	}
	if ln.Addr().(*net.TCPAddr).Port < 1024 {
		ln.Close()
		return ShareState{}, errors.New("请使用非特权端口")
	}
	path := "/" + code
	file, name := s.file, s.state.Name
	slots := make(chan struct{}, 4)
	once := len(options) != 0 && options[0]
	var used atomic.Bool
	srv := &http.Server{ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 16 << 10}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		portAddr, e := netip.ParseAddrPort(r.RemoteAddr)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if e != nil || !p.Contains(portAddr.Addr().Unmap()) || r.URL.EscapedPath() != path || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(405)
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.WriteHeader(429)
			return
		}
		if once && (used.Load() || r.Method == "GET" && !used.CompareAndSwap(false, true)) {
			w.WriteHeader(http.StatusGone)
			return
		}
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Header().Set("Content-Length", strconv.Itoa(len(file)))
		if r.Method == "GET" {
			_, _ = io.Copy(w, bytes.NewReader(file))
		}
	})
	s.srv = srv
	s.state.Running = true
	s.state.StartedAt = time.Now().UnixMilli()
	s.state.URL = (&url.URL{Scheme: "http", Host: ln.Addr().String(), Path: path}).String()
	lifetime := time.Duration(minutes) * time.Minute
	s.state.Expires = time.Now().Add(lifetime).UTC().Format(time.RFC3339)
	s.timer = time.AfterFunc(lifetime, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.srv == srv {
			s.stopShare()
		}
	})
	go func() {
		_ = srv.Serve(ln)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.srv == srv {
			s.stopShare()
		}
	}()
	return s.state, nil
}
