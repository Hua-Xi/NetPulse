package scanner

import (
	"context"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func endpointAt(a net.Addr, proto string) Endpoint {
	host, port, _ := net.SplitHostPort(a.String())
	n, _ := strconv.Atoi(port)
	return Endpoint{Target: host, Port: n, Protocol: proto, TimeoutMS: 1200}
}
func TestLocalServiceHandshakeAndRefusal(t *testing.T) {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	ep := endpointAt(l.Addr(), "tcp")
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		c, e := l.Accept()
		if e == nil {
			_, _ = io.WriteString(c, "SSH-2.0-local-fixture\r\n")
			c.Close()
		}
	}()
	engine := ConnectEngine{}
	r, e := engine.Check(context.Background(), ep)
	l.Close()
	<-sent
	if e != nil || r.Hosts[0].Services[0].State != "open" || r.Hosts[0].Services[0].Product != "SSH-2.0-local-fixture" {
		t.Fatal(r, e)
	}
	r, e = engine.Check(context.Background(), ep)
	if e != nil || r.Hosts[0].Services[0].State != "closed" {
		t.Fatal(r, e)
	}
}
func TestHTTPAndCertificate(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Server", "local")
		io.WriteString(w, "<title>Maintenance &amp; status</title>")
	})
	s := httptest.NewServer(h)
	defer s.Close()
	r, e := (ConnectEngine{}).Check(context.Background(), endpointAt(s.Listener.Addr(), "http"))
	if e != nil || r.Hosts[0].Services[0].Title != "Maintenance & status" {
		t.Fatal(r, e)
	}
	tls := httptest.NewTLSServer(h)
	defer tls.Close()
	r, e = (ConnectEngine{}).Check(context.Background(), endpointAt(tls.Listener.Addr(), "https"))
	if e != nil || r.Hosts[0].Services[0].CertDays == nil || r.Hosts[0].Services[0].Issuer == "" {
		t.Fatal(r, e)
	}
}
func TestCancelClosesSocket(t *testing.T) {
	for i := 0; i < 5; i++ {
		started := make(chan struct{})
		done := make(chan struct{})
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done(); close(done) }))
		ep := endpointAt(s.Listener.Addr(), "http")
		ctx, cancel := context.WithCancel(context.Background())
		result := make(chan error, 1)
		go func() { _, e := (ConnectEngine{}).Check(ctx, ep); result <- e }()
		select {
		case <-started:
		case <-time.After(3 * time.Second):
			cancel()
			s.Close()
			t.Fatal("server unresponsive")
		}
		cancel()
		if e := <-result; !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("connection outlived cancelled measurement")
		}
		s.Close()
	}
}

const fixture = `<?xml version="1.0"?><!DOCTYPE nmaprun><nmaprun scanner="nmap"><host><status state="up"/><address addr="192.168.1.7" addrtype="ipv4"/><address addr="00:01:02:03:04:05" addrtype="mac" vendor="Hikvision"/><hostnames><hostname name="camera.local"/></hostnames><ports><port protocol="tcp" portid="80"><state state="open" reason="reply"/><service name="http"/><script id="http-title" output="&lt;img onerror=x&gt;"/></port><port protocol="tcp" portid="554"><state state="open"/><service name="rtsp" product="camera"/></port></ports></host><host><status state="up"/><address addr="10.10.20.7" addrtype="ipv4"/><ports><port protocol="udp" portid="161"><state state="open|filtered"/></port></ports></host></nmaprun>`

func TestOfflineFilteringAndFormats(t *testing.T) {
	r, e := ImportXML(context.Background(), fixture)
	if e != nil || len(r.Hosts) != 2 {
		t.Fatal(r, e)
	}
	f := Filter{Targets: "192.168.1.0/24\n10.10.20.1-50", Exclude: "10.10.20.7", Ports: "80,554", ExcludePorts: "80"}
	out, e := f.Apply(r)
	if e != nil || len(out.Hosts) != 1 || len(out.Hosts[0].Services) != 1 || out.Hosts[0].Services[0].Port != 554 || len(r.Hosts[0].Services) != 2 {
		t.Fatal(out, e)
	}
	if r.Hosts[0].Kind != "摄像头 / 录像机" || r.Hosts[0].Services[0].Risk == "" {
		t.Fatal(r)
	}
	b, e := Export(r, "xml")
	var doc xmlRun
	if e != nil || xml.Unmarshal(b, &doc) != nil || doc.Format == "" || doc.Stats.Hosts.Total != 2 || doc.Hosts[0].Ports[0].State.State != "open" {
		t.Fatal(string(b), e)
	}
	again, e := ImportXML(context.Background(), string(b))
	if e != nil || again.Hosts[0].Services[0].Title != r.Hosts[0].Services[0].Title {
		t.Fatal(again, e)
	}
	r.Hosts[0].Name = "=formula"
	b, e = Export(r, "csv")
	rows, e2 := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(b), "\ufeff"))).ReadAll()
	if e != nil || e2 != nil || len(rows) != 4 || rows[1][1] != "'=formula" {
		t.Fatal(rows, e, e2)
	}
	b, e = Export(r, "html")
	if e != nil || strings.Contains(string(b), "<img onerror") {
		t.Fatal("unsafe HTML")
	}
}
func TestRejectsOversizeAndInvalid(t *testing.T) {
	for _, s := range []string{"garbage", "<other/>", "<nmaprun/><nmaprun/>", "<nmaprun><host/>", "<!DOCTYPE nmaprun [<!ENTITY item 'a'>]><nmaprun/>", strings.Repeat(" ", MaxBytes+1)} {
		if _, e := ImportXML(context.Background(), s); e == nil {
			t.Fatal("accepted invalid input")
		}
	}
	if _, e := ImportXML(context.Background(), "<nmaprun>"+strings.Repeat("<host><address addr='127.0.0.1'/></host>", 4097)+"</nmaprun>"); e == nil {
		t.Fatal("host cap")
	}
	if _, e := (Filter{Targets: "10.0.0.0/8"}).Apply(Report{}); e == nil {
		t.Fatal("oversized CIDR")
	}
	for _, v := range []string{"10.0.0.0/8", "127.0.0.1-254", "host host", "https://host"} {
		if _, e := (Endpoint{Target: v, Port: 80}).Normalize(); e == nil {
			t.Fatal(v)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := ImportXML(ctx, fixture); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestPassiveDeviceEvidence(t *testing.T) {
	for _, tc := range [][3]string{{"New H3C", "Comware switch", "交换机"}, {"Cisco", "Catalyst", "交换机"}, {"Dahua", "NVR", "录像机"}, {"Uniview", "RTSP camera", "摄像头"}, {"HP", "JetDirect", "打印机"}, {"", "Windows", "Windows"}, {"", "Debian Linux", "Linux"}, {"HUAWEI", "", ""}} {
		h := Host{Vendor: tc[0], Services: []Service{{State: "open", Product: tc[1]}}}
		enrich(&h)
		if (tc[2] == "" && h.Kind != "") || !strings.Contains(h.Kind, tc[2]) {
			t.Fatal(tc, h.Kind)
		}
	}
}
