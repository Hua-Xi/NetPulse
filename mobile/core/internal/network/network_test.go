package network

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLocalDiagnosticsAndProbe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer srv.Close()
	var n Network
	d, e := n.Diagnose(context.Background(), srv.URL, "127.0.0.1", "")
	if e != nil || len(d.Stages) != 4 || !d.Stages[2].OK || !d.Stages[3].OK || !strings.Contains(d.Stages[3].Detail, "204") {
		t.Fatal(d, e)
	}
	p, _ := strconv.Atoi(strings.Split(srv.Listener.Addr().String(), ":")[1])
	v, e := n.Probe(context.Background(), "127.0.0.1", p)
	if e != nil || !v.Online {
		t.Fatal(v, e)
	}
	for _, h := range []string{"", "-c 9", "foo@bar", "127.0.0.1/path"} {
		if _, e = n.Probe(context.Background(), h, 80); e == nil {
			t.Fatal(h)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if v := probeIP(ctx, net.ParseIP("192.0.2.1"), 0); v.Online || time.Since(start) > time.Second {
		t.Fatal(v)
	}
}
func TestNativeLinksAndBoundedScan(t *testing.T) {
	var n Network
	v := Links{Interfaces: []Interface{{Name: "eth0", IP: "192.0.2.1", Prefix: 24, Gateway: "192.0.2.254"}}, DNS: []string{"192.0.2.254"}}
	if e := n.SetNative(v); e != nil || n.Links().DNS[0] != v.DNS[0] {
		t.Fatal(e)
	}
	if e := n.SetNative(Links{DNS: []string{"invalid"}}); e == nil {
		t.Fatal("DNS accepted")
	}
	if _, e := Scan(context.Background(), "192.0.0.0/8"); e == nil {
		t.Fatal("scope accepted")
	}
	r, e := Scan(context.Background(), "127.0.0.1/32")
	if e != nil || len(r.Devices) != 1 || r.Devices[0].IP != "127.0.0.1" {
		t.Fatal(r, e)
	}
}

func TestMobileLinkIPv6Scope(t *testing.T) {
	var n Network
	links := Links{Interfaces: []Interface{{
		Name: "wlan0", IP: "2001:db8::100", Prefix: 64, Gateway: "fe80::1%wlan0",
		Transport: "wifi", DNS: []string{"fe80::2%wlan0"},
	}}}
	if err := n.SetNative(links); err != nil {
		t.Fatal(err)
	}
	addrs, err := n.Resolve(context.Background(), links.Interfaces[0].Gateway)
	if err != nil || len(addrs) != 1 || addrs[0].Zone != "wlan0" || addrs[0].IP.String() != "fe80::1" {
		t.Fatalf("unexpected scoped address %v, %v", addrs, err)
	}
}

func TestEmptyLinksAreSafeForWebView(t *testing.T) {
	var n Network
	if err := n.SetNative(Links{}); err != nil {
		t.Fatal(err)
	}
	if v := n.Links(); v.Interfaces == nil || v.DNS == nil || len(v.Interfaces)+len(v.DNS) != 0 {
		t.Fatal("offline snapshot must be empty arrays", v)
	}
}

func TestPausedCellularDoesNotReuseAddressOrBlockLocalLink(t *testing.T) {
	var n Network
	phone := Interface{Name: "rmnet0", IP: "192.0.2.11", Prefix: 24, Transport: "cellular"}
	wifi := Interface{Name: "wlan0", IP: "192.0.2.15", Prefix: 24, Transport: "wifi"}
	for _, step := range []struct {
		input  Links
		paused bool
		ip     string
	}{
		{Links{Interfaces: []Interface{phone}}, false, phone.IP},
		{Links{MobilePaused: true}, true, ""},
		{Links{MobilePaused: true, Interfaces: []Interface{wifi}}, false, wifi.IP},
		{Links{Interfaces: []Interface{phone}}, false, phone.IP},
	} {
		if err := n.SetNative(step.input); err != nil {
			t.Fatal(err)
		}
		got := n.Links()
		if got.MobilePaused != step.paused || got.Interfaces == nil ||
			(step.ip == "" && (len(got.Interfaces) != 0 || len(got.DNS) != 0)) ||
			(step.ip != "" && (len(got.Interfaces) != 1 || got.Interfaces[0].IP != step.ip)) {
			t.Fatalf("unexpected interface during suspension: %+v", got)
		}
	}
}
