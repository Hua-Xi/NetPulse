package topology

import (
	"testing"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestTopologyScopeCleaningAndClear(t *testing.T) {
	current := network.Interface{Transport: "wifi", Name: "wlan0", IP: "192.168.10.5", Prefix: 24, Gateway: "192.168.10.1"}
	cellular := network.Interface{Transport: "cellular", Name: "rmnet0", IP: "100.64.12.4", Prefix: 24}
	links := network.Links{Interfaces: []network.Interface{cellular, current}}
	p := site.Package{Assets: []site.Asset{
		{Device: site.Device{IP: "192.168.10.8", Name: "vxWorks/5.5 UPnP/1.0 TL-XDR3010易展版/7.0"}, Seen: "2026-11-29T06:00:00Z"},
		{Device: site.Device{IP: "192.168.10.9", Name: "_nearbypresence._tcp.local."}},
		{Device: site.Device{IP: "192.168.2.8", Name: "旧网络设备"}},
	}}
	view := VisibleGraph(p, links, nil, false)
	if view.Nodes["ip/192.168.10.8"].Label != "TL-XDR3010易展版" || view.Nodes["ip/192.168.10.9"].ID != "" || view.Nodes["ip/192.168.2.8"].ID != "" {
		t.Fatal(view.Nodes)
	}
	if len(VisibleGraph(p, network.Links{Interfaces: []network.Interface{cellular}}, nil, false).Nodes) != 1 {
		t.Fatal("cellular-only graph leaked LAN devices")
	}
	if VisibleGraph(p, links, nil, true).Nodes["ip/192.168.2.8"].ID == "" {
		t.Fatal("history lost data")
	}
	p.Graph.ClearedAt = map[string]string{"192.168.10.0/24": "2026-11-30T06:00:00Z"}
	if view = VisibleGraph(p, links, nil, false); view.Nodes["ip/192.168.10.8"].ID != "" {
		t.Fatal(view.Nodes)
	}
	p.Scans = []site.Scan{{Time: "2026-11-30T06:01:00Z", Devices: []site.Device{{IP: "192.168.10.8", State: "up"}}}}
	if VisibleGraph(p, links, nil, false).Nodes["ip/192.168.10.8"].ID == "" {
		t.Fatal("fresh scan did not repopulate cleared graph")
	}
}

func TestTopologySeparatesDifferentAndroidNetworksUsingSameSubnet(t *testing.T) {
	link := network.Interface{Transport: "wifi", Name: "wlan0", IP: "192.168.1.9", Prefix: 24, Gateway: "192.168.1.1", NetworkID: "new"}
	links := network.Links{Interfaces: []network.Interface{link}}
	p := site.Package{Scans: []site.Scan{
		{NetworkKey: "192.168.1.0/24@old", Devices: []site.Device{{IP: "192.168.1.5", State: "up", Name: "old"}}},
		{NetworkKey: "192.168.1.0/24@new", Devices: []site.Device{{IP: "192.168.1.6", State: "up", Name: "new"}}},
	}, Assets: []site.Asset{{Device: site.Device{IP: "192.168.1.7", Name: "legacy"}}}}
	view := VisibleGraph(p, links, nil, false)
	if view.Nodes["ip/192.168.1.5"].ID != "" || view.Nodes["ip/192.168.1.7"].ID != "" ||
		view.Nodes["ip/192.168.1.6"].Label != "new" {
		t.Fatal(view.Nodes)
	}
	if VisibleGraph(p, links, nil, true).Nodes["ip/192.168.1.5"].Label != "old" {
		t.Fatal("history lost the older network")
	}
}
