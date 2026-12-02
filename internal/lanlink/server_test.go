package lanlink

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"netpulse/internal/l2radar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func receiver(t *testing.T, p ProbeFunc) *Receiver {
	t.Helper()
	r, e := New("192.168.1.10:12345", t.TempDir(), netip.MustParsePrefix("192.168.1.10/24"), p)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func request(h *Receiver, method, path, token string, data []byte, peer, origin string, ifMatch ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+h.host+path, bytes.NewReader(data))
	r.RemoteAddr = net.JoinHostPort(peer, "42001")
	r.Header.Set("Origin", origin)
	for _, v := range ifMatch {
		r.Header.Add("If-Match", v)
	}
	if strings.HasSuffix(path, "/pair") {
		r.Header.Set("X-NetPulse-PIN", token)
	} else {
		r.Header.Set("X-NetPulse-Link", token)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

const peer = "192.168.1.12"

func pair(t *testing.T, h *Receiver) string {
	t.Helper()
	resp := request(h, "POST", "/netpulse-link/pair", h.Status().PIN, nil, peer, "")
	raw, e := hex.DecodeString(resp.Body.String())
	if e != nil || resp.Code != 200 || len(raw) != 32 {
		t.Fatal(resp.Code, resp.Body)
	}
	return resp.Body.String()
}
func fixture(t *testing.T, kind string) []byte {
	t.Helper()
	b, e := os.ReadFile(filepath.Join("testdata", Name(kind)))
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func TestNativeUploadDownloadAndRejectedReplacement(t *testing.T) {
	h := receiver(t, nil)
	for _, kind := range []string{"site", "playbook", "dxf"} {
		token := pair(t, h) // Mobile 1.2.1 repeats pairing for every Exchange.
		data := fixture(t, kind)
		path := "/netpulse-link/" + kind
		if w := request(h, "GET", path, token, nil, peer, ""); w.Code != 404 {
			t.Fatal(w.Code)
		}
		if e := h.Publish(kind, data); e != nil {
			t.Fatal(e)
		}
		if w := request(h, "GET", path, token, nil, peer, ""); w.Code != 200 || !bytes.Equal(w.Body.Bytes(), data) {
			t.Fatal(kind, w.Code)
		}
		if w := request(h, "PUT", path, token, data, peer, ""); w.Code != 204 {
			t.Fatal(kind, w.Code)
		}
		if w := request(h, "PUT", path, token, []byte("invalid"), peer, ""); w.Code != 400 {
			t.Fatal(w.Code)
		}
		got, e := Received(h.dir, kind)
		if e != nil || !bytes.Equal(got, data) {
			t.Fatal(kind, e)
		}
		if w := request(h, "DELETE", path, token, nil, peer, ""); w.Code != 405 {
			t.Fatal(w.Code)
		}
	}
}
func TestPairIsolationAndExpiry(t *testing.T) {
	h := receiver(t, nil)
	native := "/netpulse-link/"
	if w := request(h, "GET", native+"capabilities", "", nil, peer, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	for _, bad := range []struct{ url, peer, origin string }{{native + "pair", "192.168.9.9", ""}, {native + "pair", peer, "http://" + h.host}, {native + "pair?x", peer, ""}, {"/handset/api/pair", peer, "http://wrong.invalid"}, {"/handset/api/pair", peer, ""}} {
		if w := request(h, "POST", bad.url, h.code, nil, bad.peer, bad.origin); w.Code != 403 {
			t.Fatal(bad, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "http://wrong.invalid/netpulse-link/pair", nil)
	r.RemoteAddr = peer + ":80"
	r.Header.Set("X-NetPulse-PIN", h.code)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("Host restriction", w.Code)
	}
	token := pair(t, h)
	if w := request(h, "POST", native+"pair", h.code, nil, "192.168.1.13", ""); w.Code != 403 {
		t.Fatal("second peer paired")
	}
	if w := request(h, "GET", native+"capabilities", token, nil, "192.168.1.13", ""); w.Code != 401 {
		t.Fatal("token from other peer")
	}
	if w := request(h, "GET", native+"capabilities", "bad", nil, peer, ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	h.until = time.Now().Add(-time.Second)
	if w := request(h, "GET", native+"capabilities", token, nil, peer, ""); w.Code != 403 {
		t.Fatal("expired bearer")
	}
	locked := receiver(t, nil)
	for i := 0; i < 6; i++ {
		_ = request(locked, "POST", native+"pair", "bad", nil, peer, "")
	}
	if w := request(locked, "POST", native+"pair", locked.code, nil, peer, ""); w.Code != 403 {
		t.Fatal("PIN attempt limit")
	}
}
func TestProbeAndBrowserPair(t *testing.T) {
	count := 0
	h := receiver(t, func(ctx context.Context, action string, seconds int) (l2radar.Report, error) {
		count++
		if seconds != 4 {
			t.Fatal(seconds)
		}
		return l2radar.Report{State: "complete", Offers: []l2radar.Offer{{Server: "192.168.1.1"}}}, nil
	})
	origin := "http://" + h.host
	w := request(h, "GET", "/handset/", "", nil, peer, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "/handset/app.js") || strings.Contains(w.Body.String(), h.code) {
		t.Fatal("pair page")
	}
	w = request(h, "POST", "/handset/api/pair", h.code, nil, peer, origin)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	token := w.Body.String()
	for _, bad := range []string{`{"action":"radar","index":3}`, `{"action":"scan"}`, `{"action":"radar","seconds":40}`, `{"action":"radar"}{}`} {
		if w = request(h, "POST", "/netpulse-link/probe", token, []byte(bad), peer, ""); w.Code != 400 {
			t.Fatal(bad, w.Code)
		}
	}
	if count != 0 {
		t.Fatal("rejected requests ran")
	}
	for _, action := range []string{"dhcp_rogue", "radar"} {
		b, _ := json.Marshal(ProbeRequest{Action: action})
		w = request(h, "POST", "/handset/api/probe", token, b, peer, origin)
		var got struct {
			Action string
			Report l2radar.Report
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Action != action || got.Report.Offers[0].Server != "192.168.1.1" {
			t.Fatal(w.Code, w.Body)
		}
	}
	h = receiver(t, nil)
	token = pair(t, h)
	if w = request(h, "POST", "/netpulse-link/probe", token, []byte(`{"action":"radar"}`), peer, ""); w.Code != 501 {
		t.Fatal("disabled probe")
	}
}

// Optional test hook for the unmodified mobile Exchange implementation. The
// executable takes origin, pin, kind, direction, path and binds 127.0.0.2/24.
func TestMobile121Exchange(t *testing.T) {
	client := os.Getenv("NETPULSE_MOBILE121_EXCHANGE")
	if client == "" {
		t.Skip("set NETPULSE_MOBILE121_EXCHANGE to the mobile Go client wrapper")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	h, e := New(l.Addr().String(), t.TempDir(), netip.MustParsePrefix("127.0.0.1/24"), nil)
	if e != nil {
		l.Close()
		t.Fatal(e)
	}
	server := &http.Server{Handler: h, ReadHeaderTimeout: time.Second}
	go server.Serve(l)
	defer server.Close()
	for _, kind := range []string{"site", "playbook", "dxf"} {
		data := fixture(t, kind)
		st := h.Status()
		if e = h.Publish(kind, data); e != nil {
			t.Fatal(e)
		}
		for _, direction := range []string{"push", "pull"} {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			cmd := exec.CommandContext(ctx, client, st.Origin, st.PIN, kind, direction, filepath.Join("testdata", Name(kind)))
			out, e := cmd.CombinedOutput()
			cancel()
			if e != nil {
				t.Fatalf("%s %s: %s %v", kind, direction, out, e)
			}
			if direction == "pull" && !bytes.Equal(out, data) {
				t.Fatal("mobile pull changed bytes", kind)
			}
		}
		got, e := Received(h.dir, kind)
		if e != nil || !bytes.Equal(got, data) {
			t.Fatal("mobile push", kind, e)
		}
	}
}
func TestProbeBusyAndDocumentLimits(t *testing.T) {
	entered, done := make(chan struct{}), make(chan struct{})
	h := receiver(t, func(ctx context.Context, _ string, _ int) (l2radar.Report, error) {
		close(entered)
		<-done
		return l2radar.Report{}, nil
	})
	token := pair(t, h)
	completed := make(chan struct{})
	go func() {
		defer close(completed)
		request(h, "POST", "/netpulse-link/probe", token, []byte(`{"action":"radar"}`), peer, "")
	}()
	<-entered
	w := request(h, "PUT", "/netpulse-link/dxf", token, fixture(t, "dxf"), peer, "")
	close(done)
	<-completed
	if w.Code != 429 {
		t.Fatal(w.Code)
	}
	r := httptest.NewRequest("PUT", "http://"+h.host+"/netpulse-link/dxf", io.LimitReader(zeroReader{}, Limit+1))
	r.RemoteAddr = peer + ":22"
	r.Header.Set("X-NetPulse-Link", token)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal(w.Code)
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) { clear(p); return len(p), nil }
