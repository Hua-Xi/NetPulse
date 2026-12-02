package remote

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func TestPairingTargets(t *testing.T) {
	for _, bad := range []string{"https://example.com/remote", "http://127.0.0.1:8888", "file:///tmp", "http://[::1]", "http://224.0.0.1", "http://10.0.0.1//foo", "http://admin:pw@192.168.3.4", "https://192.168.1.2/a?PIN=123456", "http://192.168.1.2:0", "http://host.local"} {
		if _, e := desktopURL(bad, false); e == nil {
			t.Errorf("accepted invalid URL %s", bad)
		}
	}
	for _, good := range []string{"http://10.0.0.2/mobile?p=2#drawing", "https://[fc00::1]:8765/desk", "https://172.31.1.4", "http://169.254.1.5/remote"} {
		if _, e := desktopURL(good, false); e != nil {
			t.Errorf("refused valid %s", good)
		}
	}
}

func TestDesktopProxy(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	mux := http.NewServeMux()
	ws := websocket.Handler(func(c *websocket.Conn) {
		defer c.Close()
		buf := make([]byte, 8)
		n, e := c.Read(buf)
		if e == nil {
			c.Write(buf[:n])
		}
	})
	mux.Handle("/waves", ws)
	mux.HandleFunc("/nested/page", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-NetPulse-Bootstrap") != "" {
			t.Error("bootstrap header reached desktop")
		}
		if r.URL.RawQuery != "view=waves%2Bimage" {
			t.Error("desktop query changed")
		}
		http.SetCookie(w, &http.Cookie{Name: "desk", Value: "ram-only", Path: "/", MaxAge: 3600})
		w.Header().Set("Link", "<https://example.com/a>; rel=preload")
		io.WriteString(w, "page")
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if string(b) != "pin=048203" || r.Method != "POST" {
			t.Error("desktop login body did not arrive")
		}
		if r.Header.Get("Cookie") != "desk=ram-only" || r.Header.Get("X-NetPulse-Token") != "" {
			t.Error("device cookies or local token leaked")
		}
		http.Redirect(w, r, "/paired", 307)
	})
	mux.HandleFunc("/external", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL+"/capture", 307) })
	mux.HandleFunc("/paired", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "paired") })
	desk := httptest.NewServer(mux)
	defer desk.Close()
	u, e := desktopURL(desk.URL+"/nested/page?view=waves%2Bimage", true)
	if e != nil {
		t.Fatal(e)
	}
	s, c, e := start(u)
	if e != nil {
		t.Fatal(e)
	}
	defer s.stop()
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }, Timeout: 4 * time.Second}
	boot := func(key string) *http.Response {
		req, _ := http.NewRequest("GET", s.local.String()+"/_netpulse_remote_start", nil)
		req.Header.Set("X-NetPulse-Bootstrap", key)
		reply, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		reply.Body.Close()
		return reply
	}
	if r := boot("bad"); r.StatusCode != 403 {
		t.Fatal("accepted wrong bootstrap key")
	}
	b := boot(c.Bootstrap)
	if cookies := b.Cookies(); b.StatusCode != 303 || b.Header.Get("Location") != c.URL || len(cookies) != 1 || cookies[0].Value != c.Key || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatal("missing bootstrap redirect or protected cookie")
	}
	if r := boot(c.Bootstrap); r.StatusCode != 403 {
		t.Fatal("replayed bootstrap key")
	}
	fetch := func(method, endpoint, body, key, origin string) *http.Response {
		req, e := http.NewRequest(method, endpoint, strings.NewReader(body))
		if e != nil {
			t.Fatal(e)
		}
		if key != "" {
			req.AddCookie(&http.Cookie{Name: c.CookieName, Value: key})
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		req.Header.Set("X-NetPulse-Token", "local-secret")
		req.Header.Set("X-NetPulse-Bootstrap", c.Bootstrap)
		r, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		return r
	}
	if r := fetch("GET", c.URL, "", "", ""); r.StatusCode != 403 {
		t.Fatal("unauthenticated proxy use")
	}
	if r := fetch("GET", c.URL, "", c.Key, other.URL); r.StatusCode != 403 {
		t.Fatal("foreign origin got access")
	}
	r := fetch("GET", c.URL, "", c.Key, "")
	if r.StatusCode != 200 || r.Header.Get("Set-Cookie") != "" || r.Header.Get("Link") != "" || r.Header.Get("Content-Security-Policy") == "" {
		t.Fatal("unfiltered reply")
	}
	base := s.local.String()
	r = fetch("POST", base+"/login", "pin=048203", c.Key, base)
	if r.StatusCode != 307 || r.Header.Get("Location") != base+"/paired" {
		t.Fatal("same-origin redirect not rewritten")
	}
	r = fetch("POST", base+"/external", "pin=048203", c.Key, base)
	if r.StatusCode != 502 || r.Header.Get("Location") != "" || hits.Load() != 0 {
		t.Fatal("external redirect permitted")
	}
	cfg, e := websocket.NewConfig("ws://"+s.local.Host+"/waves", base)
	if e != nil {
		t.Fatal(e)
	}
	cfg.Header.Set("Cookie", c.CookieName+"="+c.Key)
	conn, e := websocket.DialConfig(cfg)
	if e != nil {
		t.Fatal(e)
	}
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, e = conn.Write([]byte("wave")); e != nil {
		t.Fatal(e)
	}
	buf := make([]byte, 4)
	if _, e = io.ReadFull(conn, buf); e != nil || string(buf) != "wave" {
		t.Fatal("real websocket proxy failed", e)
	}
	s.stop()
	if _, e = conn.Read(buf); e == nil {
		t.Error("hijacked stream persisted after closing the session")
	}
	conn.Close()
}

func TestRedirectOrigin(t *testing.T) {
	a, _ := url.Parse("http://192.168.3.4/live")
	b, _ := url.Parse("http://192.168.3.4:80/after")
	if !sameOrigin(a, b) {
		t.Fatal("same default port rejected")
	}
}
