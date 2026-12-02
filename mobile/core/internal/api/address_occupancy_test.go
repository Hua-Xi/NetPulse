package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"strings"
	"testing"
)

func TestOccupancySourcesAndInterruptedProbe(t *testing.T) {
	for _, tc := range []struct {
		e                  occupancyEvidence
		complete, neighbor bool
		want               string
	}{
		{occupancyEvidence{Current: []string{"TCP/80 主机回应，端口拒绝连接"}}, true, false, "observed"},
		{occupancyEvidence{History: "昨日的摄像头", Reservation: "前台机位"}, true, false, "recorded"},
		{occupancyEvidence{}, true, true, "recorded"},
		{occupancyEvidence{}, true, false, "quiet"},
		{occupancyEvidence{Reservation: "前台"}, false, false, "incomplete"},
		{occupancyEvidence{}, false, false, "incomplete"},
	} {
		if got := occupancyState(tc.e, tc.complete, tc.neighbor); got != tc.want {
			t.Fatal(got, tc.want)
		}
	}
}
func TestOccupancyHistoryNeverCrossesNetwork(t *testing.T) {
	ip := "192.0.2.25"
	p := site.Package{Reservations: []site.Reservation{{IP: ip, Note: "大厅", Reserved: true}},
		Scans:  []site.Scan{{NetworkKey: "wifi", Time: "2025-01-02T15:04:05Z", Devices: []site.Device{{IP: ip, State: "up", Name: "摄像头"}}}},
		Assets: []site.Asset{{NetworkKey: "usb", Device: site.Device{IP: ip}, Name: "另一现场设备"}}}
	history, reservation := occupancyRecords(p, "wifi", ip)
	if history != "历史扫描  摄像头 · 2025-01-02T15:04:05Z" || reservation != "已预留 · 大厅" {
		t.Fatal(history, reservation)
	}
	if h, _ := occupancyRecords(p, "", ip); h != "" {
		t.Fatal("unscoped history")
	}
	if h, r := occupancyRecords(p, "usb", "192.0.2.21"); h != "" || r != "" {
		t.Fatal("other address history")
	}
}
func TestPinnedProbeOverlappingRoute(t *testing.T) {
	a := network.Interface{Name: "wlan0", IP: "192.0.2.12", Prefix: 24, NetworkID: "2"}
	b := network.Interface{Name: "eth0", IP: "192.0.2.18", Prefix: 24, NetworkID: "3"}
	target := netip.MustParseAddr("192.0.2.60")
	if !ambiguousProbeRoute(network.Links{Interfaces: []network.Interface{a, b}}, b, target) || ambiguousProbeRoute(network.Links{Interfaces: []network.Interface{a}}, a, target) {
		t.Fatal("incorrect route identity")
	}
}

func TestOccupancyRejectsStaleOrInvalidTargetsBeforeProbing(t *testing.T) {
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p, _ := st.Snapshot()
	sid := p.Project.ID
	if sid == "" {
		sid = "legacy." + p.Project.Name
	}
	s := New("localhost", "fixture", st)
	defer s.Close()
	link := network.Interface{Index: 4, Name: "fixture", IP: "192.0.2.14", Prefix: 24, NetworkID: "current", Transport: "wifi"}
	if err = s.net.SetNative(network.Links{Interfaces: []network.Interface{link}}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ site, netid, target, why string }{
		{sid, "previous", "192.0.2.64", "网卡或网络已变化"},
		{"another", "current", "192.0.2.64", "现场已切换"},
		{sid, "current", "192.0.2.0", "广播地址"},
		{sid, "current", "192.0.2.255", "广播地址"},
		{sid, "current", "198.51.100.8", "超出"},
		{sid, "current", "example.com", "单个有效"},
	} {
		b, _ := json.Marshal(map[string]string{"site": c.site, "networkID": c.netid, "target": c.target, "ip": link.IP, "adapter": link.Name})
		r := httptest.NewRequest("POST", "http://localhost/api/ipam/occupancy", bytes.NewReader(b))
		if _, err = s.checkOccupancy(context.Background(), r); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Fatalf("%s returned %v", c.target, err)
		}
	}
}
