// Package remote exposes four fixed diagnostic actions on a single LAN interface.
package remote

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

//go:embed mobile.html
var page []byte

type Snapshot struct {
	Ping    []float64 `json:"ping"`
	Cable   string    `json:"cable"`
	Blame   string    `json:"blame"`
	Capture string    `json:"capture"`
}
type Status struct {
	URL    string `json:"url"`
	PIN    string `json:"pin"`
	Paired bool   `json:"paired"`
}
type Server struct {
	mu            sync.Mutex
	status        Status
	session       string
	tries         int
	expires, last time.Time
	busy          bool
	server        *http.Server
	cancel        context.CancelFunc
	done          chan struct{}
}

func LAN(s string) bool {
	a, e := netip.ParseAddr(s)
	if e != nil || !a.Is4() || !a.IsPrivate() {
		return false
	}
	as, _ := net.InterfaceAddrs()
	for _, v := range as {
		p, e := netip.ParsePrefix(v.String())
		if e == nil && p.Addr() == a {
			return true
		}
	}
	return false
}

type Frame struct {
	JPEG []byte
	At   time.Time
}
type Preview func() Frame

func Start(parent context.Context, ip string, read func() Snapshot, act func(context.Context, string) error, preview ...Preview) (*Server, error) {
	if !LAN(ip) {
		return nil, errors.New("请选择本机局域网 IPv4 地址")
	}
	ln, e := net.Listen("tcp4", net.JoinHostPort(ip, "0"))
	if e != nil {
		return nil, e
	}
	return start(parent, ln, read, act, preview...)
}
func start(parent context.Context, ln net.Listener, read func() Snapshot, act func(context.Context, string) error, preview ...Preview) (*Server, error) {
	n, e := rand.Int(rand.Reader, big.NewInt(1000000))
	if e != nil {
		ln.Close()
		return nil, e
	}
	var key [32]byte
	if _, e = rand.Read(key[:]); e != nil {
		ln.Close()
		return nil, e
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Server{status: Status{URL: "http://" + ln.Addr().String(), PIN: fmt.Sprintf("%06d", n)}, session: hex.EncodeToString(key[:]), expires: time.Now().Add(5 * time.Minute), cancel: cancel, done: make(chan struct{})}
	var handlers sync.WaitGroup
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		if ctx.Err() != nil {
			s.mu.Unlock()
			http.Error(w, "遥控已关闭", http.StatusServiceUnavailable)
			return
		}
		handlers.Add(1)
		s.mu.Unlock()
		defer handlers.Done()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; img-src 'self' blob:; frame-ancestors 'none'; form-action 'self'")
		if r.Host != ln.Addr().String() || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
			http.Error(w, "来源无效", 403)
			return
		}
		if r.URL.Path == "/" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 128)
		if r.URL.Path == "/pair" && r.Method == "POST" {
			if e := r.ParseForm(); e != nil {
				http.Error(w, "请求过长", 400)
				return
			}
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.status.PIN == "" || s.tries >= 6 || time.Now().After(s.expires) {
				http.Error(w, "请在电脑上重新开启配对", 403)
				return
			}
			s.tries++
			if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("pin")), []byte(s.status.PIN)) != 1 {
				http.Error(w, "配对码不对", 403)
				return
			}
			s.status.PIN = ""
			s.status.Paired = true
			http.SetCookie(w, &http.Cookie{Name: "device", Value: s.session, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			w.WriteHeader(204)
			return
		}
		cookie, e := r.Cookie("device")
		s.mu.Lock()
		paired := s.status.Paired
		s.mu.Unlock()
		if !paired || e != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.session)) != 1 {
			http.Error(w, "请先配对", 401)
			return
		}
		if r.URL.Path == "/frame" && r.Method == "GET" {
			if len(preview) == 0 {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			f := preview[0]()
			if len(f.JPEG) == 0 || time.Since(f.At) > 30*time.Second {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", "image/jpeg")
			w.Header().Set("X-Captured-At", f.At.UTC().Format(time.RFC3339))
			_, _ = w.Write(f.JPEG)
			return
		}
		if r.URL.Path == "/state" && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(read())
			return
		}
		name := strings.TrimPrefix(r.URL.Path, "/action/")
		if r.Method != "POST" || r.URL.Path != "/action/"+name || (name != "ping" && name != "cable" && name != "blame" && name != "capture") {
			http.NotFound(w, r)
			return
		}
		s.mu.Lock()
		if s.busy || time.Since(s.last) < 2*time.Second || ctx.Err() != nil {
			s.mu.Unlock()
			http.Error(w, "请稍后再试", 429)
			return
		}
		s.busy = true
		s.last = time.Now()
		s.mu.Unlock()
		defer func() { s.mu.Lock(); s.busy = false; s.mu.Unlock() }()
		op, stop := context.WithTimeout(ctx, 20*time.Second)
		defer stop()
		if e := act(op, name); e != nil {
			http.Error(w, "检查未完成，请查看电脑端网卡或驱动", 503)
			return
		}
		w.WriteHeader(204)
	})
	s.server = &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 20 * time.Second, MaxHeaderBytes: 4096}
	go func() { <-ctx.Done(); s.server.Close() }()
	go func() {
		defer close(s.done)
		s.server.Serve(ln)
		cancel()
		s.mu.Lock()
		s.mu.Unlock()
		handlers.Wait()
	}()
	return s, nil
}
func (s *Server) Status() Status { s.mu.Lock(); defer s.mu.Unlock(); return s.status }
func (s *Server) Close()         { s.cancel(); <-s.done }
