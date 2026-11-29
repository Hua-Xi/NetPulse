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
