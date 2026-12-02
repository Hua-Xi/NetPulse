package topology

import (
	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"testing"
)

func TestPeerSurveyIsVisibleOnSelectedNetworkAndAfterClear(t *testing.T) {
	links := network.Links{Interfaces: []network.Interface{{Name: "eth0", IP: "192.168.11.10", Prefix: 24, Gateway: "192.168.11.1", NetworkID: "cable", Transport: "ethernet"}}}
	key := NetworkKey(links)
	p := site.Package{Graph: site.Graph{ClearedAt: map[string]string{key: "2026-12-02T12:10:00Z"}}}
	v := lanlink.ProbeResult{Action: "radar", Report: lanlink.ProbeReport{Frames: 7, Top: []lanlink.Source{{MAC: "02:11:22:33:44:55", Frames: 7}}}}
	scan := site.Scan{ID: "old", Time: "2026-12-02T12:00:00Z", Scope: "192.168.11.0/24", NetworkKey: key}
	RecordPeerSurvey(&p, links, "192.168.11.2", scan, v)
	if view := VisibleGraph(p, links, nil, false); view.Nodes["peer-survey/old"].ID != "" {
		t.Fatal(view.Nodes)
	}
	scan.ID, scan.Time = "fresh", "2026-12-02T12:12:00Z"
	RecordPeerSurvey(&p, links, "192.168.11.2", scan, v)
	view := VisibleGraph(p, links, nil, false)
	n := view.Nodes["peer-survey/fresh/02:11:22:33:44:55"]
	if n.MAC == "" || n.IP != "" || n.Parent != "peer-survey/fresh" || p.Graph.Nodes["peer-survey/old"].ID != "" {
		t.Fatal(view.Nodes)
	}
	links.Interfaces[0].NetworkID = "different"
	if again := VisibleGraph(p, links, nil, false); again.Nodes[n.ID].ID != "" {
		t.Fatal(again)
	}
}
func TestDHCPServerIdentityNotOfferedLeaseOrRelayMAC(t *testing.T) {
	links := network.Links{Interfaces: []network.Interface{{Name: "wifi", IP: "10.1.2.10", Prefix: 24}}}
	p := site.Package{}
	v := lanlink.ProbeResult{Action: "dhcp_rogue", Report: lanlink.ProbeReport{Offers: []lanlink.Offer{{Server: "10.1.2.3", Address: "10.1.2.250", MAC: "02:00:11:22:33:44", Relay: "10.1.2.1"}, {Server: "10.2.3.4"}, {Server: "10.1.2.3"}}}}
	RecordPeerSurvey(&p, links, "10.1.2.9", site.Scan{ID: "sample"}, v)
	ds := p.Scans[0].Devices
	if len(ds) != 2 || ds[1].IP != "10.1.2.3" || ds[1].MAC != "" {
		t.Fatal(ds)
	}
}
