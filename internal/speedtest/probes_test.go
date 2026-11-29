package speedtest

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/toolbox"
	"strings"
	"testing"
	"time"
)

func TestBoundedTransfer(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			n, e := io.Copy(io.Discard, r.Body)
			if e != nil {
				return
			}
			if n != 1<<20 {
				t.Errorf("upload bytes %d", n)
			}
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("x", 4096))
	}))
	defer s.Close()
	cfg := Config{Source: "custom", DownloadURL: s.URL, UploadURL: s.URL, Seconds: 2, Streams: 2}
	r, e := Run(context.Background(), cfg)
	if e != nil || r.Download.Bytes == 0 || r.Upload.Bytes == 0 || r.Upload.Mbps <= 0 || r.Upload.Bytes > 64<<20 {
		t.Fatal(r, e)
	}
	cfg.DownloadURL = "http://usr:password@localhost"
	if _, e := Run(context.Background(), cfg); e == nil {
		t.Fatal("credential in URL")
	}
	cfg.DownloadURL = s.URL
	cfg.Streams = 5
	if _, e := Run(context.Background(), cfg); e == nil {
		t.Fatal("stream cap")
	}
}
func TestSpeedCancelAndFailure(t *testing.T) {
	started := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done() }))
	defer s.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, e := Run(ctx, Config{Source: "custom", DownloadURL: s.URL, Seconds: 15, Streams: 1})
		done <- e
	}()
	<-started
	stop()
	select {
	case e := <-done:
		if e == nil {
			t.Fatal("cancel lost")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer fail.Close()
	r, e := Run(context.Background(), Config{Source: "custom", DownloadURL: fail.URL, Streams: 1})
	if e != nil || r.Download.Bytes != 0 || !strings.Contains(r.Download.Note, "429") {
		t.Fatal(r, e)
	}
}
func TestDoHAndComparison(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "example.com" || r.URL.Query().Get("type") != "A" {
			t.Error(r.URL.Query())
		}
		io.WriteString(w, `{"Status":0,"Answer":[{"type":5,"data":"alias.example."},{"type":1,"data":"192.0.2.3"}]}`)
	}))
	defer s.Close()
	local := func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP("192.0.2.1")}, nil }
	r, e := compareDNS(context.Background(), " EXAMPLE.COM. ", []dnsLookup{local, local, local, httpsDNS(s.URL)})
	if e != nil || len(r) != 4 || len(r[3].IPs) != 1 || r[3].IPs[0] != "192.0.2.3" || !strings.Contains(r[0].Note, "差异") {
		t.Fatal(r, e)
	}
	if _, e := DNS(context.Background(), "https://example.com"); e == nil {
		t.Fatal("accepted URL")
	}
}
func TestTLSExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	v, e := SSL(context.Background(), srv.URL)
	if e != nil || !v.Matched || v.Trusted || v.Level != "danger" {
		t.Fatal(v, e)
	}
	chain := []*x509.Certificate{srv.Certificate()}
	roots := x509.NewCertPool()
	roots.AddCert(chain[0])
	for _, test := range []struct {
		days  int
		level string
	}{{31, "ok"}, {30, "ok"}, {29, "warning"}, {7, "warning"}, {6, "danger"}, {-1, "danger"}} {
		now := chain[0].NotAfter.Add(-24 * time.Hour * time.Duration(test.days))
		v := inspectCertificate("127.0.0.1", chain, now, roots)
		if v.Days != test.days || v.Level != test.level {
			t.Error(test, v)
		}
	}
}
func TestSocketBreakdown(t *testing.T) {
	rows := []toolbox.Socket{{PortInfo: toolbox.Port{Protocol: "UDP", PID: 1, Process: "dns"}}}
	for i := 0; i < 120; i++ {
		rows = append(rows, toolbox.Socket{State: "TIME_WAIT", RemotePort: 443, PortInfo: toolbox.Port{Protocol: "TCP6", PID: 8, Process: "web"}})
	}
	r := aggregate(rows)
	if r.Total != 121 || r.TCP != 120 || r.UDP != 1 || len(r.Warnings) != 1 || r.Services[0].Name != "TCP/443" || r.Processes[0].Count != 120 {
		b, _ := json.Marshal(r)
		t.Fatal(string(b))
	}
}
