package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/roster"
)

func TestSurveyBaselineSuccessTimeoutAndScope(t *testing.T) {
	s, _ := makeFabric(t)
	defer s.Close()
	p, gen := s.store.Snapshot()
	link := network.Interface{Index: 98, Name: "usb-test", IP: "192.0.2.4", Prefix: 24, Transport: "ethernet", NetworkID: "47"}
	install := func(l network.Interface) {
		t.Helper()
		if e := s.net.SetNative(network.Links{Interfaces: []network.Interface{l}}); e != nil {
			t.Fatal(e)
		}
	}
	install(link)
	a := network.Device{IP: "192.0.2.64", MAC: "02:00:00:00:00:01", Serial: "A1", Name: "门口", State: "online"}
	b := a
	b.MAC, b.Serial = "02:00:00:00:00:02", "B2"
	record := func(l network.Interface, scope, mode string, complete bool, ds ...network.Device) network.Report {
		t.Helper()
		s.surveys.invalidate()
		report := network.Report{Devices: ds, Adapter: l.Name, IP: l.IP, Scope: scope, Completed: complete}
		if err := s.surveys.record(gen, p, l, surveyNetworkKey(network.Links{Interfaces: []network.Interface{l}}, l), mode, &report); err != nil {
			t.Fatal(err)
		}
		return report
	}
	call := func(op, json string) (any, error) {
		return s.surveyReview(httptest.NewRequest("POST", "/api/survey/"+op, strings.NewReader(json)), "survey/"+op)
	}
	mark := func(id string) error { _, e := call("baseline", `{"receipt":"`+id+`"}`); return e }
	r := record(link, link.IP, "discover", true, a)
	if e := mark(r.Receipt); e != nil {
		t.Fatal(e)
	}
	fresh := record(link, link.IP, "discover", true, a, b)
	k := observedIdentity(b).Key()
	if fresh.ArrivalLabels[k] != "刚接入" {
		t.Fatal(fresh)
	}
	partial := record(link, link.IP, "discover", false, b)
	if partial.Receipt != "" || mark(fresh.Receipt) == nil {
		t.Fatal("stale or incomplete scan can set baseline")
	}
	for _, opts := range []struct{ scope, mode string }{{link.IP, "scan"}, {"192.0.2.0/25", "discover"}} {
		other := record(link, opts.scope, opts.mode, true, a, b)
		if other.BaselineAt != "" || len(other.ArrivalLabels) != 0 {
			t.Fatal(other)
		}
	}
	eth := link
	eth.Name = "eth-other"
	eth.Index++
	other := record(eth, link.IP, "discover", true, a, b)
	if other.BaselineAt != "" {
		t.Fatal("matched other interface")
	}
	r = record(link, link.IP, "discover", true, a, b)
	if r.ArrivalLabels[k] != "持续可见" {
		t.Fatal(r)
	}
	ro, e := call("roster", `{"receipt":"`+r.Receipt+`","text":"IP\n192.0.2.64"}`)
	if e != nil {
		t.Fatal(e)
	}
	if got := ro.(roster.Result); len(got.Rows) != 1 || got.Rows[0].State != "身份冲突" {
		t.Fatal(got)
	}
	install(eth)
	if e := mark(r.Receipt); e == nil {
		t.Fatal("old link accepted")
	}
}

func TestSurveyArrivalSerialOnlyAndARPClue(t *testing.T) {
	serial := network.Device{Serial: "S", IP: "192.0.2.1", MACFromNeighbor: true, MAC: "02:00:00:00:00:01", IdentityAmbiguous: true}
	first := observedIdentity(serial)
	if first.MAC != "" || first.Conflict {
		t.Fatal(first)
	}
	serial.IP = "192.0.2.2"
	current := observedIdentity(serial)
	if v := arrivalLabels([]observedID{first}, nil, []observedID{current})[current.Key()]; v != "地址变化" {
		t.Fatal(v)
	}
	serial.Serial = ""
	clue := observedIdentity(serial)
	if v := arrivalLabels(nil, nil, []observedID{clue})[clue.Key()]; v != "身份待核对" {
		t.Fatal(v)
	}
}

func TestScanAfterWiFiChangeRefusedBeforeAnyProbe(t *testing.T) {
	s, _ := makeFabric(t)
	defer s.Close()
	if err := s.net.SetNative(network.Links{Interfaces: []network.Interface{{Name: "wlan0", IP: "192.0.2.100", Prefix: 24, Transport: "wifi", NetworkID: "second"}}}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/api/scan", strings.NewReader(`{"adapter":"wlan0","ip":"192.0.2.100","networkId":"first","cidr":"invalid"}`))
	if _, err := s.handle(req, "scan"); err == nil || !strings.Contains(err.Error(), "网络已切换") {
		t.Fatal("same address on a new network", err)
	}
}
