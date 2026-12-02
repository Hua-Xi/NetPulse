package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"net/netip"
	"netpulse.mobile/internal/network"
	"testing"
)

func TestTimerAttributionAndPortRefusal(t *testing.T) {
	q := powerQuery{IP: "192.0.2.10", MAC: "02-11-22-33-44-55", Serial: "A"}
	a := observedID{IP: q.IP, MAC: "02:11:22:33:44:55", Serial: "A"}
	if !verifiedPowerDevice([]observedID{a}, q) {
		t.Fatal("lost selected device")
	}
	if verifiedPowerDevice([]observedID{a, {IP: q.IP, MAC: "02:11:22:33:44:56", Serial: "B"}}, q) {
		t.Fatal("accepted duplicate IP")
	}
	a.Conflict = true
	if verifiedPowerDevice([]observedID{a}, q) {
		t.Fatal("accepted disputed identity")
	}
	listener, e := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	ip := netip.MustParseAddr("127.0.0.1")
	r := managementRead(context.Background(), ip, ip, []int{port})
	if !r.Responded || r.State != "ok" || r.AtMS == 0 {
		t.Fatal(r)
	}
	listener.Close()
	r = managementRead(context.Background(), ip, ip, []int{port})
	if !r.Responded || r.State != "waiting" || r.AtMS == 0 {
		t.Fatal(r)
	}
}

func TestPowerReadRequiresFreshScopeAndKeepsUnmeasured(t *testing.T) {
	s, _ := makeFabric(t)
	defer s.Close()
	p, gen := s.store.Snapshot()
	link := network.Interface{Index: 83, Name: "usb-power", IP: "192.0.2.2", Prefix: 24, NetworkID: "fixture-net"}
	links := network.Links{Interfaces: []network.Interface{link}}
	if e := s.net.SetNative(links); e != nil {
		t.Fatal(e)
	}
	report := network.Report{IP: link.IP, Adapter: link.Name, Scope: "192.0.2.0/24", Completed: true, Devices: []network.Device{
		{IP: "192.0.2.9", MAC: "02:00:00:00:00:09", Serial: "N9", State: "online"},
	}}
	if e := s.surveys.record(gen, p, link, surveyNetworkKey(links, link), "scan", &report); e != nil {
		t.Fatal(e)
	}
	read := func() (any, error) {
		q := powerQuery{Receipt: report.Receipt, IP: "192.0.2.9", MAC: "02:00:00:00:00:09", Serial: "N9"}
		body, _ := json.Marshal(q)
		return s.powerRead(httptest.NewRequest("POST", "/api/power/media", bytes.NewReader(body)), "media")
	}
	v, e := read()
	if e != nil || v.(powerReading).State != "untested" {
		t.Fatal(v, e)
	}
	other := link
	other.NetworkID = "other"
	links.Interfaces = []network.Interface{other}
	if e = s.net.SetNative(links); e != nil {
		t.Fatal(e)
	}
	if _, e = read(); e == nil {
		t.Fatal("same subnet on another network accepted")
	}
	links.Interfaces = []network.Interface{link}
	if e = s.net.SetNative(links); e != nil {
		t.Fatal(e)
	}
	if err := s.store.Import(p); err != nil {
		t.Fatal(err)
	}
	if _, e = read(); e == nil {
		t.Fatal("old site generation accepted")
	}
}
