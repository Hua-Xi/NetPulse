package topology

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"netpulse.mobile/internal/mactrace"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestStarPhysicalObservationPortAndRoundTrip(t *testing.T) {
	p := site.Package{Schema: site.Schema, Project: site.Project{ID: "fixture", Name: "工地"}, Assets: []site.Asset{
		{Device: site.Device{IP: "10.0.0.1", Name: "core"}},
		{Device: site.Device{IP: "10.0.0.2", MAC: "02:00:00:00:00:02", Name: "edge"}},
	}}
	g := Build(p, network.Links{})
	a, b := "ip/10.0.0.1", "ip/10.0.0.2"
	if g.Nodes[a].Parent != root || g.Nodes[b].Parent != root {
		t.Fatal("without evidence both are logical peers")
	}
	MergeLLDP(&g, "10.0.0.1", "core", []Link{{LocalPort: "Gi1/0/24", RemotePort: "Gi0/1", Name: "edge", MAC: "02:00:00:00:00:02", IP: "10.0.0.2"}})
	port := "port/" + a + "/Gi1/0/24"
	if g.Nodes[b].Parent != port || g.Nodes[port].Parent != a || !strings.Contains(g.Nodes[b].Evidence, "Gi0/1") {
		t.Fatal(g.Nodes)
	}
	MergeLLDP(&g, "10.0.0.2", "edge", []Link{{LocalPort: "Gi0/1", RemotePort: "Gi1/0/24", IP: "10.0.0.1"}})
	if g.Nodes["port/"+b+"/Gi0/1"].Peer != a || g.Nodes[a].Parent != root {
		t.Fatal("reciprocal LLDP formed a cycle")
	}
	p.Graph = site.Graph(g)
	raw, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := site.Decode(bytes.NewReader(raw))
	if e != nil || !reflect.DeepEqual(p.Graph, restored.Graph) {
		t.Fatal("import/export lost physical topology", e)
	}
}

func TestGatewayAndRoleEvidenceStayInSubnet(t *testing.T) {
	asset := func(ip, kind string) site.Asset { return site.Asset{Device: site.Device{IP: ip, Kind: kind}} }
	p := site.Package{Assets: []site.Asset{asset("10.4.0.2", "交换机"), asset("10.4.0.3", "NVR"), asset("10.4.0.22", "摄像头"), asset("10.4.0.7", ""), asset("10.5.0.22", "摄像头"), asset("10.6.0.1", "")}}
	links := network.Links{Interfaces: []network.Interface{{IP: "10.4.0.20", Gateway: "10.4.0.1", Prefix: 24}, {IP: "10.5.0.20", Gateway: "10.5.0.1", Prefix: 24}}}
	g := Build(p, links)
	parent := func(ip string) string { return g.Nodes["ip/"+ip].Parent }
	if parent("10.4.0.1") != root || parent("10.4.0.2") != "ip/10.4.0.1" || parent("10.4.0.3") != "ip/10.4.0.2" || parent("10.4.0.22") != "ip/10.4.0.3" || parent("10.4.0.7") != "ip/10.4.0.2" || parent("10.5.0.22") != "ip/10.5.0.1" || parent("10.6.0.1") != root {
		t.Fatal(g.Nodes)
	}
	p.Graph = site.Graph(g)
	p.Assets = append(p.Assets, asset("10.4.0.8", "switch"), asset("10.4.0.9", "录像机"))
	g = Build(p, links)
	if parent("10.4.0.22") != "ip/10.4.0.1" || parent("10.4.0.7") != "ip/10.4.0.1" {
		t.Fatal("ambiguous candidate still used", g.Nodes)
	}
}
func TestPortMoveFDBAndImportedFields(t *testing.T) {
	const mac = "02:00:00:00:00:02"
	p := site.Package{Assets: []site.Asset{{Device: site.Device{IP: "10.0.0.2", MAC: mac}}}}
	g := Build(p, network.Links{})
	MergeLLDP(&g, "10.0.0.1", "S", nil)
	MergeFDB(&g, "10.0.0.1", []mactrace.Endpoint{{Port: "Gi1", MAC: mac}})
	id := "ip/10.0.0.2"
	sw := "ip/10.0.0.1"
	if g.Nodes[id].Parent != "port/"+sw+"/Gi1" || !strings.HasPrefix(g.Nodes[id].Evidence, "FDB 单一") {
		t.Fatal(g.Nodes)
	}
	MergeLLDP(&g, "10.0.0.1", "S", []Link{{LocalPort: "Gi2", IP: "10.0.0.2"}})
	MergeLLDP(&g, "10.0.0.1", "S", []Link{{LocalPort: "Gi3", IP: "10.0.0.2"}})
	MergeFDB(&g, "10.0.0.1", []mactrace.Endpoint{{Port: "Gi4", MAC: mac}})
	if g.Nodes[id].Parent != "port/"+sw+"/Gi3" || !strings.HasPrefix(g.Nodes[id].Evidence, "LLDP") {
		t.Fatal("old/weak observation overrode latest unambiguous LLDP", g.Nodes[id])
	}
	n := g.Nodes[sw]
	n.Fog, n.External, n.Peer = true, true, id
	g.Nodes[sw] = n
	MergeLLDP(&g, "10.0.0.1", "S", nil)
	if n = g.Nodes[sw]; !n.Fog || !n.External || n.Peer != id {
		t.Fatal("lost imported metadata", n)
	}
}

func TestConnectedGatewayWithoutInventory(t *testing.T) {
	g := Build(site.Package{}, network.Links{Interfaces: []network.Interface{{IP: "10.9.0.12", Gateway: "10.9.0.1", Prefix: 24}}})
	if n := g.Nodes["ip/10.9.0.1"]; n.Parent != root || n.IP != "10.9.0.1" {
		t.Fatal(g.Nodes)
	}
}

func TestFieldViewUsesIPv4LANAndKeepsObservedDevices(t *testing.T) {
	links := network.Links{Interfaces: []network.Interface{
		{Name: "wlan0", IP: "192.168.0.5", Gateway: "192.168.0.1", Prefix: 24, Transport: "wifi"},
		{Name: "wlan0", IP: "2001:db8::5", Gateway: "fe80::1%wlan0", Prefix: 64, Transport: "wifi"},
		{Name: "rmnet0", IP: "10.178.7.5", Gateway: "10.178.7.1", Prefix: 24, Transport: "cellular"},
		{Name: "tun0", IP: "172.16.0.5", Gateway: "172.16.0.1", Prefix: 24, Transport: "vpn"},
	}}
	g := Graph{}
	addRoot(&g)
	const oldGateway = "ip/10.178.7.1"
	const ipv6 = "ip/fe80::1%wlan0"
	const historical = "ip/192.168.12.42"
	g.Add(Node{ID: oldGateway, IP: "10.178.7.1", Parent: root, Evidence: gatewayEvidence})
	g.Add(Node{ID: ipv6, IP: "fe80::1%wlan0", Parent: root, Evidence: gatewayEvidence})
	g.Add(Node{ID: historical, IP: "192.168.12.42", Parent: ipv6, Peer: oldGateway, Manual: true})
	g.Add(Node{ID: "ip/192.168.0.5", IP: "192.168.0.5", Parent: root})
	p := site.Package{Graph: site.Graph(g), Assets: []site.Asset{
		{Device: site.Device{IP: "192.168.0.60", Name: "IPC 60"}, Name: "门口摄像机"},
	}}
	neighbors := []network.ARPNeighbor{
		{IP: "192.168.0.22", MAC: "02:00:00:00:00:22", Interface: "wlan0"},
		{IP: "192.168.0.60", MAC: "02:00:00:00:00:60", Interface: "wlan0"},
		{IP: "192.168.0.30", MAC: "02:00:00:00:00:30", Interface: "rmnet0"},
		{IP: "192.168.9.22", MAC: "02:00:00:00:00:23", Interface: "wlan0"},
	}
	raw := BuildWithNeighbors(p, links, neighbors)
	view := FieldView(raw, links)
	gw := "ip/192.168.0.1"
	if view.Nodes[gw].Parent != root || view.Nodes["ip/192.168.0.60"].Label != "门口摄像机" {
		t.Fatal("missing Wi-Fi gateway or recorded device", view.Nodes)
	}
	if arp := view.Nodes["ip/192.168.0.22"]; arp.Parent != gw || arp.MAC != neighbors[0].MAC || !strings.Contains(arp.Evidence, "本机 ARP") {
		t.Fatal("missing IPv4 Wi-Fi neighbor", arp)
	}
	for _, id := range []string{oldGateway, ipv6, "ip/172.16.0.1", "ip/192.168.0.5", "ip/192.168.0.30", "ip/192.168.9.22"} {
		if _, ok := view.Nodes[id]; ok {
			t.Fatal("unexpected node in the field view", id)
		}
	}
	if view.Nodes[historical].Parent != root || view.Nodes[historical].Peer != "" ||
		view.Nodes[historical].Manual || raw.Nodes[historical].Parent != ipv6 || !raw.Nodes[historical].Manual {
		t.Fatal("filtered view lost the child node or changed saved evidence")
	}
}
