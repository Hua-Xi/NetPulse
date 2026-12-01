package network

import (
	"context"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestDiagnosisEvidenceForIsolatedLink(t *testing.T) {
	var n Network
	if err := n.SetNative(Links{Interfaces: []Interface{{Name: "other", IP: "127.0.0.2", Prefix: 8, Gateway: "127.0.0.1"}}}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer srv.Close()
	d, err := n.DiagnoseOnLink(context.Background(), srv.URL, "", "invalid-dns-unused", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"skipped", "skipped", "passed", "failed"}
	for i, s := range d.Stages {
		if s.Status != want[i] || s.OK != (want[i] == "passed") || strings.Contains(s.Summary, "127.0.0") {
			t.Errorf("stage %d: %+v", i, s)
		}
	}
	if !strings.Contains(d.Stages[2].Summary, "未使用 TLS") || !strings.Contains(d.Stages[3].Summary, "503") {
		t.Fatal(d)
	}
	old, err := n.Diagnose(context.Background(), srv.URL, "", "")
	if err != nil || !old.Stages[0].OK {
		t.Fatal(old, err)
	}
}

func TestDiagnosisEarlyExitEvidence(t *testing.T) {
	var n Network
	dnsFail, err := n.DiagnoseOnLink(context.Background(), "http://offline.invalid", "", "invalid", nil)
	if err != nil || dnsFail.Stages[1].Status != "failed" || dnsFail.Stages[2].Status != "not_run" || dnsFail.Stages[3].Status != "not_run" {
		t.Fatal(dnsFail, err)
	}

	// This local HTTPS server has a test certificate which the client must reject.
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("untrusted server received HTTP request") }))
	defer tlsServer.Close()
	d, err := n.DiagnoseOnLink(context.Background(), tlsServer.URL, "", "", nil)
	if err != nil || d.Stages[2].Status != "failed" || !strings.Contains(d.Stages[2].Summary, "TCP 已连接，TLS 握手失败") || d.Stages[3].Status != "not_run" {
		t.Fatal(d, err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	scoped, err := n.DiagnoseOnLink(ctx, "http://[fe80::1%25wlan0]/", "", "unused", nil)
	if err != nil || scoped.Stages[1].Status != "skipped" || scoped.Stages[2].Status != "failed" {
		t.Fatal(scoped, err)
	}
}

func TestRequestedPortCannotPassFromPing(t *testing.T) {
	socket, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer socket.Close()
	port := socket.Addr().(*net.TCPAddr).Port
	var n Network
	p, err := n.Probe(context.Background(), "127.0.0.1", port)
	if err != nil || !p.Online || p.Method != "TCP/"+strconv.Itoa(port) || p.Detail != "端口已连接" {
		t.Fatal(p, err)
	}
	socket.Close()
	refused, err := n.Probe(context.Background(), "127.0.0.1", port)
	if err != nil || !refused.Online || refused.Detail != "主机回应，端口拒绝连接" {
		t.Fatal(refused, err)
	}
}

func TestSelectedLinkWithoutDNSDoesNotBorrowCellularDNS(t *testing.T) {
	dns, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer dns.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 4096)
		for {
			sz, addr, err := dns.ReadFrom(buf)
			if err != nil {
				return
			}
			var query dnsmessage.Message
			if query.Unpack(buf[:sz]) != nil {
				continue
			}
			response := dnsmessage.Message{Header: dnsmessage.Header{ID: query.ID, Response: true, RecursionAvailable: true}, Questions: query.Questions}
			for _, q := range query.Questions {
				if q.Type == dnsmessage.TypeA {
					response.Answers = append(response.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: q.Name, Type: q.Type, Class: q.Class, TTL: 1}, Body: &dnsmessage.AResource{A: [4]byte{127, 0, 0, 1}}})
				}
			}
			if raw, e := response.Pack(); e == nil {
				_, _ = dns.WriteTo(raw, addr)
			}
		}
	}()
	defer func() { dns.Close(); <-done }()
	queries := 0
	n := Network{lookupServer: func(ctx context.Context, host, _ string) ([]net.IPAddr, error) {
		queries++
		return lookupDNSAt(ctx, host, dns.LocalAddr().String())
	}}
	ipv4 := "127.0.0.1"
	if err := n.SetNative(Links{
		Interfaces: []Interface{
			{Name: "wifi", IP: "192.0.2.1", Prefix: 24, DNS: []string{}},
			{Name: "cell", IP: "198.51.100.1", Prefix: 24, DNS: []string{ipv4}},
		},
		DNS: []string{ipv4},
	}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	hostURL := strings.Replace(srv.URL, ipv4, "field-test.invalid", 1)
	selected := n.Links().Interfaces[0].DNS
	d, err := n.DiagnoseOnLink(context.Background(), hostURL, "", ipv4, selected)
	if queries != 0 || err != nil || d.Stages[1].Status != "unavailable" || d.Stages[2].Status != "not_run" || d.Stages[3].Status != "not_run" {
		t.Fatal(d, err)
	}
	d, err = n.DiagnoseOnLink(context.Background(), srv.URL, "", "", selected)
	if err != nil || d.Stages[1].Status != "skipped" || !d.Stages[3].OK {
		t.Fatal(d, err)
	}
	// Legacy callers use the resolver on the simulated active link.
	d, err = n.DiagnoseOnLink(context.Background(), hostURL, "", "", nil)
	if queries != 1 || err != nil || !d.Stages[1].OK || !d.Stages[3].OK {
		t.Fatal(d, err)
	}
}

func TestSelectedDNSUsesRemainingServers(t *testing.T) {
	servers := []string{"192.0.2.1", "192.0.2.2", "fe80::3%wlan0"}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	calls := []string{}
	ips, err := lookupDNSList(ctx, "camera.test", servers, func(sub context.Context, host, server string) ([]net.IPAddr, error) {
		calls = append(calls, server)
		if host != "camera.test" {
			t.Fatal(host)
		}
		if server == servers[0] {
			deadline, ok := sub.Deadline()
			if !ok || time.Until(deadline) > 210*time.Millisecond {
				t.Fatal("first resolver could starve the rest")
			}
		}
		if server != servers[2] {
			return nil, context.DeadlineExceeded
		}
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	})
	if err != nil || len(ips) != 1 || strings.Join(calls, ",") != strings.Join(servers, ",") {
		t.Fatal(ips, calls, err)
	}
}
