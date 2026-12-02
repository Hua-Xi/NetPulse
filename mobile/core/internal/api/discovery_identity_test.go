package api

import (
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"testing"
)

func TestSurveyKeepsSameIPDevicesAndNetworkSpecificRoles(t *testing.T) {
	s, _ := makeFabric(t)
	defer s.Close()
	_, gen := s.store.Snapshot()
	const ip, a, b = "192.168.0.8", "02:a0:00:00:00:01", "02:b0:00:00:00:01"
	save := func(key string, batch []network.Device) {
		t.Helper()
		var rows []site.Device
		for _, d := range batch {
			rows = append(rows, site.Device{IP: d.IP, MAC: d.MAC, Name: d.Name, State: "up"})
		}
		if err := s.observeFabricSurvey(gen, rows, "discover", ip, network.Report{Devices: batch}, key); err != nil {
			t.Fatal(err)
		}
	}
	r1 := network.Device{IP: ip, MAC: a, Name: "first", Kind: "摄像机", State: "online"}
	r2 := network.Device{IP: ip, MAC: b, Name: "second", Kind: "录像机", State: "online"}
	save("site-network-A", []network.Device{r1, r2})
	save("site-network-A", []network.Device{r2, r1})
	r1.Name = "other network"
	save("site-network-B", []network.Device{r1})
	p, _ := s.store.Snapshot()
	if len(p.Assets) != 3 || len(p.Scans) != 3 {
		t.Fatal(p.Assets, p.Scans)
	}
	for _, a := range p.Assets {
		want := "摄像机"
		if a.Device.MAC == b {
			want = "录像机"
		}
		if a.Device.Kind != want || (a.Device.Name == "other network") != (a.NetworkKey == "site-network-B") {
			t.Fatal(a)
		}
	}
}
