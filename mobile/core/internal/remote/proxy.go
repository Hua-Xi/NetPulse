// Package remote serves one explicitly selected desktop origin on a separate loopback
// port. The remote page receives neither the mobile engine token nor a native bridge.
package remote

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

var live struct {
	sync.Mutex
	s *session
}

type connection struct {
	URL        string `json:"url"`
	Key        string `json:"key"`
	CookieName string `json:"cookieName"`
	Bootstrap  string `json:"bootstrap"`
}
type session struct {
	desktop   *url.URL
	local     *url.URL
	key       string
	bootstrap string
	server    *http.Server
	transport *http.Transport
	jar       http.CookieJar
	mu        sync.Mutex
	sockets   map[net.Conn]bool
	closed    bool
	timer     *time.Timer
	proxy     *httputil.ReverseProxy
}

func desktopURL(raw string, fixtures bool) (*url.URL, error) {
	invalid := errors.New("请粘贴电脑显示的 HTTP 或 HTTPS 局域网地址")
	if len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t") {
		return nil, invalid
	}
	u, e := url.Parse(raw)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Opaque != "" {
		return nil, invalid
	}
	a, e := netip.ParseAddr(u.Hostname())
	if e != nil || a.Zone() != "" {
		return nil, invalid
	}
	a = a.Unmap()
	if !(a.IsPrivate() || a.IsLinkLocalUnicast() || fixtures && a.IsLoopback()) {
		return nil, invalid
	}
	if port := u.Port(); port != "" {
		n, e := strconv.Atoi(port)
		if e != nil || n < 1 || n > 65535 {
			return nil, invalid
		}
	}
	if strings.HasPrefix(u.EscapedPath(), "//") {
		return nil, invalid
	}
	q, e := url.ParseQuery(u.RawQuery)
	if e != nil {
		return nil, invalid
	}
	for k := range q {
		if strings.EqualFold(k, "pin") {
			return nil, errors.New("请将六位 PIN 填在单独的输入框")
		}
	}
	return u, nil
}

func Handle(r *http.Request, path string) (any, error) {
	if r.Method != http.MethodPost {
		return nil, errors.New("遥控操作需要 POST")
	}
	var req struct {
		URL string `json:"url"`
		Key string `json:"key"`
	}
	d := json.NewDecoder(io.LimitReader(r.Body, 8192))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		return nil, errors.New("遥控参数无效")
	}
	switch path {
	case "open":
		u, e := desktopURL(req.URL, false)
		if e != nil {
			return nil, e
		}
		s, c, e := start(u)
		if e != nil {
			return nil, e
		}
		live.Lock()
		prev := live.s
		live.s = s
		live.Unlock()
		if prev != nil {
			prev.stop()
		}
		return c, nil
	case "close":
		live.Lock()
		s := live.s
		if s != nil && subtle.ConstantTimeCompare([]byte(s.key), []byte(req.Key)) == 1 {
			live.s = nil
		} else {
			s = nil
		}
		live.Unlock()
		if s != nil {
			s.stop()
		}
		return map[string]bool{"ok": true}, nil
	}
	return nil, errors.New("未知遥控操作")
}

func start(u *url.URL) (*session, connection, error) {
	var seed [64]byte
	if _, e := rand.Read(seed[:]); e != nil {
		return nil, connection{}, errors.New("无法生成本机会话")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, connection{}, errors.New("本机遥控端口不可用")
	}
	jar, _ := cookiejar.New(nil)
	local := &url.URL{Scheme: "http", Host: l.Addr().String()}
	transport := &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ResponseHeaderTimeout: 15 * time.Second, TLSHandshakeTimeout: 6 * time.Second, IdleConnTimeout: 30 * time.Second, MaxIdleConnsPerHost: 6}
	s := &session{desktop: u, local: local, key: hex.EncodeToString(seed[:32]), bootstrap: hex.EncodeToString(seed[32:]), transport: transport, jar: jar, sockets: make(map[net.Conn]bool)}
	s.proxy = &httputil.ReverseProxy{Rewrite: s.rewrite, ModifyResponse: s.response, Transport: transport, ErrorLog: log.New(io.Discard, "", 0), ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
		http.Error(w, "电脑未响应或返回了外部地址", http.StatusBadGateway)
	}}
	s.server = &http.Server{Handler: s, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32768, ConnState: s.state, ErrorLog: log.New(io.Discard, "", 0)}
	// Hard lifetime also releases orphaned WebSockets after an Android process interruption.
	s.timer = time.AfterFunc(4*time.Hour, s.stop)
	go s.server.Serve(l)
	entry := *u
	entry.Scheme, entry.Host = local.Scheme, local.Host
	return s, connection{URL: entry.String(), Key: s.key, CookieName: s.cookieName(), Bootstrap: s.bootstrap}, nil
}

func (s *session) cookieName() string { return "np_remote_" + s.local.Port() }

// Hijacked websocket connections no longer belong to http.Server.Close.
func (s *session) state(c net.Conn, state http.ConnState) {
	s.mu.Lock()
	switch state {
	case http.StateNew:
		if !s.closed {
			s.sockets[c] = true
		}
	case http.StateClosed:
		delete(s.sockets, c)
	}
	closed := s.closed && state == http.StateNew
	s.mu.Unlock()
	if closed {
		c.Close()
	}
}
func (s *session) stop() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.timer.Stop()
	var conns []net.Conn
	for c := range s.sockets {
		conns = append(conns, c)
	}
	s.sockets = nil
	s.mu.Unlock()
	s.server.Close()
	for _, c := range conns {
		c.Close()
	}
	s.transport.CloseIdleConnections()
	live.Lock()
	if live.s == s {
		live.s = nil
	}
	live.Unlock()
}

func (s *session) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Host != s.local.Host || strings.HasPrefix(r.URL.EscapedPath(), "//") {
		http.Error(w, "遥控会话已结束", 403)
		return
	}
	// Fetches initiated by another loopback port can carry host cookies.
	if o := r.Header.Get("Origin"); o != "" && o != s.local.String() {
		http.Error(w, "来源不匹配", 403)
		return
	}
	if ref := r.Referer(); ref != "" {
		u, e := url.Parse(ref)
		if e != nil || u.Scheme != s.local.Scheme || u.Host != s.local.Host {
			http.Error(w, "来源不匹配", 403)
			return
		}
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		http.Error(w, "来源不匹配", 403)
		return
	}
	// API 24 can omit a natively inserted cookie on the first WebView navigation.
	// Establish it in the HTTP cookie store with a one-use, local-only header.
	if r.URL.Path == "/_netpulse_remote_start" && r.Header.Get("X-NetPulse-Bootstrap") != "" {
		s.mu.Lock()
		ok := r.Method == http.MethodGet && !s.closed && s.bootstrap != "" &&
			subtle.ConstantTimeCompare([]byte(s.bootstrap), []byte(r.Header.Get("X-NetPulse-Bootstrap"))) == 1
		if ok {
			s.bootstrap = ""
		}
		s.mu.Unlock()
		if !ok {
			http.Error(w, "配对入口已失效", 403)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: s.key, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
		dest := *s.desktop
		dest.Scheme, dest.Host = s.local.Scheme, s.local.Host
		w.Header().Set("Location", dest.String())
		w.WriteHeader(http.StatusSeeOther)
		return
	}
	auth, e := r.Cookie(s.cookieName())
	if e != nil || subtle.ConstantTimeCompare([]byte(auth.Value), []byte(s.key)) != 1 {
		http.Error(w, "遥控会话已结束", 403)
		return
	}
	if r.Header.Get("Service-Worker") != "" || (r.Method == "CONNECT" || r.Method == "TRACE") {
		http.Error(w, "不支持该请求", 403)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<20)
	s.proxy.ServeHTTP(w, r)
}

func (s *session) rewrite(p *httputil.ProxyRequest) {
	p.Out.URL.Scheme, p.Out.URL.Host = s.desktop.Scheme, s.desktop.Host
	p.Out.Host = s.desktop.Host
	h := p.Out.Header
	h.Del("Cookie")
	h.Del("Referer")
	h.Del("X-NetPulse-Token")
	h.Del("X-NetPulse-Bootstrap")
	if h.Get("Origin") != "" {
		h.Set("Origin", s.desktop.Scheme+"://"+s.desktop.Host)
	}
	for _, c := range s.jar.Cookies(p.Out.URL) {
		p.Out.AddCookie(c)
	}
}

// Compare effective ports as a redirect can spell out the protocol's default port.
func sameOrigin(a, b *url.URL) bool {
	port := func(u *url.URL) string {
		if p := u.Port(); p != "" {
			return p
		}
		if u.Scheme == "https" {
			return "443"
		}
		return "80"
	}
	return a.User == nil && a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && port(a) == port(b)
}
func (s *session) response(r *http.Response) error {
	h := r.Header
	if loc := h.Get("Location"); loc != "" {
		dest, e := r.Request.URL.Parse(loc)
		if e != nil || !sameOrigin(dest, s.desktop) || strings.HasPrefix(dest.EscapedPath(), "//") || strings.Contains(loc, "\\") {
			return errors.New("外部地址")
		}
		dest.Scheme, dest.Host = s.local.Scheme, s.local.Host
		h.Set("Location", dest.String())
	}
	s.jar.SetCookies(r.Request.URL, r.Cookies())
	// Desktop cookies (including persistent cookies) live only in the per-session jar.
	for _, k := range []string{"Set-Cookie", "Refresh", "Link", "Alt-Svc", "Report-To", "Reporting-Endpoints", "NEL", "Content-Security-Policy-Report-Only", "Clear-Site-Data", "Access-Control-Allow-Origin"} {
		h.Del(k)
	}
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	// Keep any tighter policy supplied by the desktop page.
	h.Add("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; media-src 'self' blob:; connect-src 'self' ws://"+s.local.Host+"; worker-src 'self' blob:; form-action 'self'; base-uri 'self'; object-src 'none'; frame-src 'none'; frame-ancestors 'none'")
	return nil
}
