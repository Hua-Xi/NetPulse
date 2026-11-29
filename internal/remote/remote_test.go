package remote

import (
	"context"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestPairingAndReadOnlyBoundary(t *testing.T) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	called := make(chan string, 2)
	s, e := start(context.Background(), ln, func() Snapshot { return Snapshot{Cable: "在线"} }, func(c context.Context, k string) error { called <- k; return nil })
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	st := s.Status()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: time.Second * 3}
	req := func(path, method, body, origin string) int {
		r, _ := http.NewRequest(method, st.URL+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		v, e := client.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		v.Body.Close()
		return v.StatusCode
	}
	if len(st.PIN) != 6 || req("/state", "GET", "", "") != 401 || req("/pair", "POST", "pin=x", "") != 403 || req("/pair", "POST", "pin="+st.PIN, "http://outside.invalid") != 403 {
		t.Fatal("unpaired")
	}
	if req("/pair", "POST", url.Values{"pin": {st.PIN}}.Encode(), "") != 204 || !s.Status().Paired || s.Status().PIN != "" || req("/pair", "POST", "pin="+st.PIN, "") != 403 {
		t.Fatal("one time PIN")
	}
	if req("/state", "GET", "", "") != 200 || req("/action/switch", "POST", "", "") != 404 || req("/action/ping", "GET", "", "") != 404 || req("/action/ping", "POST", "", "") != 204 || req("/action/ping", "POST", "", "") != 429 {
		t.Fatal("action limits")
	}
	if <-called != "ping" {
		t.Fatal("action")
	}
	if LAN("0.0.0.0") || LAN("127.0.0.1") || LAN("8.8.8.8") {
		t.Fatal("unsafe listener")
	}
}
