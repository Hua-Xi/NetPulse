package topology

import "testing"

func TestHiddenServiceTypesAndCleanProductNamesOnLegacyGraph(t *testing.T) {
	g := Graph{Nodes: map[string]Node{
		"ip/10.0.0.2": {ID: "ip/10.0.0.2", IP: "10.0.0.2", Label: "_nearbypresence._tcp.local.", Evidence: "mDNS"},
		"ip/10.0.0.3": {ID: "ip/10.0.0.3", IP: "10.0.0.3", Label: "vxWorks/5.5 UPnP/1.0 TL-XDR3010易展版/7.0"},
	}}
	g.Observe("lan", "", "", "10.0.0.4", "", "_svc._udp.local.", "mDNS", false)
	v := g.View(nil)
	if len(v.Nodes) != 2 || v.Nodes["ip/10.0.0.3"].Label != "TL-XDR3010易展版" {
		t.Fatal(v.Nodes)
	}
}
