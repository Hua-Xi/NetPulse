package remote

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func TestPairedPhoneCanOnlyReadSelectedFrame(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var stale atomic.Bool
	pic := []byte{255, 216, 255, 217}
	s, err := start(context.Background(), ln, func() Snapshot { return Snapshot{} }, func(context.Context, string) error { t.Error("unexpected device operation"); return nil }, func() Frame {
		at := time.Now()
		if stale.Load() {
			at = at.Add(-31 * time.Second)
		}
		return Frame{pic, at}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st := s.Status()
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 2 * time.Second}
	get := func(want int) {
		t.Helper()
		r, e := client.Get(st.URL + "/frame")
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		v, _ := io.ReadAll(r.Body)
		if r.StatusCode != want || r.Header.Get("Cache-Control") != "no-store" {
			t.Fatal(r.StatusCode, want)
		}
		if want == 200 && (!bytes.Equal(v, pic) || r.Header.Get("Content-Type") != "image/jpeg") {
			t.Fatal("bad frame")
		}
	}
	get(401)
	r, err := client.PostForm(st.URL+"/pair", url.Values{"pin": {st.PIN}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	get(200)
	stale.Store(true)
	get(204)
	for _, p := range []string{"/frame", "/action/lens", "/action/poe-cycle"} {
		r, e := client.Post(st.URL+p, "text/plain", nil)
		if e != nil {
			t.Fatal(e)
		}
		r.Body.Close()
		if r.StatusCode != 404 {
			t.Fatal(p, r.StatusCode)
		}
	}
}
