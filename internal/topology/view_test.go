package topology

import (
	"strings"
	"testing"
)

func TestViewSingleRootMergeRoutesAndAdvice(t *testing.T) {
	g := Graph{}
	g.Observe("nic", "192.168.1.1", "", "192.168.1.5", "00:01:02:03:04:05", "摄像头", "ARP", false)
	g.Observe("nic", "192.168.1.1", "", "127.1.2.3", "", "测试", "ARP", false)
	g.Add(Node{ID: "route/8.8.8.8", Label: "MTR"})
	g.Add(Node{ID: "hop/8.8.8.8/1/gw", IP: "192.168.1.1", Parent: "route/8.8.8.8"})
	g.Add(Node{ID: "hop/8.8.8.8/2/x", Fog: true, Parent: "hop/8.8.8.8/1/gw"})
	g.Add(Node{ID: "hop/8.8.8.8/3/x", Fog: true, Parent: "hop/8.8.8.8/2/x"})
	g.Add(Node{ID: "hop/8.8.8.8/4/end", IP: "8.8.8.8", Parent: "hop/8.8.8.8/3/x"})
	v := g.View(nil)
	seen := map[string]bool{}
	roots := 0
	for _, n := range v.Nodes {
		if n.Parent == "" {
			roots++
		}
		if loop(n.IP) || n.IP != "" && seen[n.IP] {
			t.Fatal(n)
		}
		seen[n.IP] = true
	}
	if roots != 1 || v.Nodes[localRoot].Label != "本机" || v.Nodes["hop/8.8.8.8/2/x"].Label != "未知跳点 ×2" || !v.Nodes["hop/8.8.8.8/4/end"].External {
		t.Fatal(v)
	}
	if len(v.Hints) != 1 || v.Nodes[v.HintIDs[0]].External || strings.Contains(v.Hints[0], "8.8.8.8") {
		t.Fatal(v.Hints)
	}
}

func TestHomeWiFiTopology(t *testing.T) {
	var g Graph
	gw := "192.168.0.1"
	anchor := "ip/" + gw
	g.Observe("WLAN", gw, "", "192.168.0.101", "", "历史设备", "扫描", true)
	old := "segment/" + anchor
	g.Add(Node{ID: old, Parent: anchor, Fog: true})
	g.Add(Node{ID: "ip/192.168.0.100", IP: "192.168.0.100", Parent: old})
	g.Observe("WLAN", gw, "", "192.168.2.10", "", "其他网段", "扫描", true)
	g.Observe("历史快照", "", "", "192.168.9.10", "", "旧记录", "扫描", true)
	delete(g.Nodes, "ip/192.168.9.10")
	prev := "route/8.8.8.8"
	for _, ip := range []string{gw, "192.168.1.1", "10.191.48.1"} {
		id := "hop/8.8.8.8/" + ip
		g.Add(Node{ID: id, IP: ip, Label: ip, Parent: prev})
		prev = id
	}
	g.NormalizeGroups()
	v := g.ViewForLink(nil, gw)
	group := v.Nodes["ip/192.168.0.100"].Parent
	if group == "" || v.Nodes["ip/192.168.0.101"].Parent != group || group == v.Nodes["ip/192.168.2.10"].Parent || !strings.Contains(v.Nodes[group].Label, "Wi-Fi") {
		t.Fatal(v)
	}
	if _, exists := v.Nodes["link/历史快照"]; exists {
		t.Fatal("empty historical branch")
	}
	modem := v.Nodes["hop/8.8.8.8/192.168.1.1"]
	if !modem.Uplink || modem.External || modem.Parent != anchor || !v.Nodes[prev].Uplink || v.Nodes[prev].Parent != modem.ID || v.Nodes[group].Uplink {
		t.Fatal(v)
	}
}
