package speedtest

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestMeasuredDirectionsAndJitter(t *testing.T) {
	payload := bytes.Repeat([]byte{42}, 4096)
	var heads, gets, posts atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "HEAD":
			heads.Add(1)
		case "GET":
			gets.Add(1)
			w.Write(payload)
		case "POST":
			n, err := io.Copy(io.Discard, r.Body)
			if err == nil && n == r.ContentLength {
				posts.Add(1)
			} else {
				w.WriteHeader(400)
			}
		}
	}))
	defer srv.Close()
	eng := Engine{}
	got, err := eng.Run(context.Background(), Config{Source: "custom", DownloadURL: srv.URL, UploadURL: srv.URL, Seconds: 1, Streams: 2, RateMbps: 2})
	if err != nil || heads.Load() != 6 || gets.Load() == 0 || posts.Load() == 0 || got.Samples != 5 || got.LatencyMs <= 0 {
		t.Fatal(got, err)
	}
	for _, v := range []Measurement{got.Download, got.Upload} {
		if v.Bytes <= 0 || v.Mbps <= 0 || v.Mbps > 2.15 {
			t.Fatal(v)
		}
	}
}
func TestOperatorChoiceAndCancel(t *testing.T) {
	e := Engine{}
	for _, cfg := range []Config{{}, {DownloadURL: "https://user:pw@site.invalid/"}, {DownloadURL: "http://192.0.2.1:", Streams: 1}, {DownloadURL: "http://127.0.0.1", RateMbps: 501}} {
		if _, err := e.Run(context.Background(), cfg); err == nil {
			t.Fatal("accepted", cfg)
		}
	}
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { started <- struct{}{}; <-r.Context().Done() }))
	defer srv.Close()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() { _, err := e.Run(ctx, Config{DownloadURL: srv.URL, Seconds: 15}); done <- err }()
	<-started
	stop()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("cancel lost")
		}
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
}
func TestHTTPFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) }))
	defer srv.Close()
	r, err := (Engine{}).Run(context.Background(), Config{DownloadURL: srv.URL, Seconds: 1, Streams: 1})
	if err != nil || r.Download.Bytes != 0 || !strings.Contains(r.Download.Note, "429") || r.Samples != 0 {
		t.Fatal(r, err)
	}
}
func dnsWire(query []byte, last byte) ([]byte, error) {
	var q dnsmessage.Message
	if err := q.Unpack(query); err != nil {
		return nil, err
	}
	q.Response = true
	q.Answers = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: q.Questions[0].Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 30}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, last}}}}
	return q.Pack()
}
func TestDNSAndDoHOnSelectedEndpoints(t *testing.T) {
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	go func() {
		var b [4096]byte
		for {
			n, a, err := socket.ReadFrom(b[:])
			if err != nil {
				return
			}
			ans, err := dnsWire(b[:n], 3)
			if err == nil {
				socket.WriteTo(ans, a)
			}
		}
	}()
	doh := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("name") != "desk.example" {
			t.Error("wrong name")
		}
		if r.URL.Path == "/json" {
			io.WriteString(w, `{"Status":0,"Answer":[{"type":1,"data":"192.0.2.5"}]}`)
			return
		}
		wire, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("dns"))
		if err != nil {
			t.Error(err)
			return
		}
		ans, err := dnsWire(wire, 4)
		if err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "application/dns-message")
		w.Write(ans)
	}))
	defer doh.Close()
	roots := x509.NewCertPool()
	roots.AddCert(doh.Certificate())
	var phoneCalls atomic.Int32
	e := Engine{roots: roots, Resolve: func(_ context.Context, _ string) ([]net.IPAddr, error) {
		phoneCalls.Add(1)
		return []net.IPAddr{{IP: net.IPv4(192, 0, 2, 8)}}, nil
	}}
	r, err := e.DNS(context.Background(), DNSConfig{Host: "Desk.Example.", Server: socket.LocalAddr().String(), DoHURL: doh.URL + "/wire"})
	if err != nil || len(r) != 2 || strings.Join(r[0].IPs, ",") != "192.0.2.3" || strings.Join(r[1].IPs, ",") != "192.0.2.4" || !strings.Contains(r[1].Note, "差异") || phoneCalls.Load() != 0 {
		t.Fatal(r, err)
	}
	r, err = e.DNS(context.Background(), DNSConfig{Host: "desk.example", DoHURL: doh.URL + "/json"})
	if err != nil || len(r) != 1 || strings.Join(r[0].IPs, ",") != "192.0.2.5" {
		t.Fatal(r, err)
	}
	r, err = e.DNS(context.Background(), DNSConfig{Host: "desk.example"})
	if err != nil || len(r) != 1 || phoneCalls.Load() != 1 || strings.Join(r[0].IPs, ",") != "192.0.2.8" {
		t.Fatal(r, err)
	}
	for _, cfg := range []DNSConfig{{Host: "https://desk.example"}, {Host: "desk.example", Server: "127.0.0.1:65536"}, {Host: "desk.example", DoHURL: "http://desk.example/dns-query"}} {
		if _, err = e.DNS(context.Background(), cfg); err == nil {
			t.Fatal(cfg)
		}
	}
}
func TestTLSVerificationAndExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	e := Engine{}
	v, err := e.SSL(context.Background(), srv.URL)
	if err != nil || !v.Matched || v.Trusted || v.Level != "danger" {
		t.Fatal(v, err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	e.roots = roots
	v, err = e.SSL(context.Background(), srv.URL)
	if err != nil || !v.Trusted {
		t.Fatal(v, err)
	}
	for _, tc := range []struct {
		days  int
		level string
	}{{30, "ok"}, {29, "warning"}, {7, "warning"}, {6, "danger"}, {-1, "danger"}} {
		now := srv.Certificate().NotAfter.Add(-time.Duration(tc.days) * 24 * time.Hour)
		got := inspectCertificate("127.0.0.1", []*x509.Certificate{srv.Certificate()}, now, roots)
		if got.Days != tc.days || got.Level != tc.level {
			t.Fatal(got)
		}
	}
}
