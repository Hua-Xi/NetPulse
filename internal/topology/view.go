package topology

import (
	"fmt"
	"net/netip"
	"netpulse/internal/discovery"
	"sort"
	"strings"
)

const localRoot = "this-computer"

func isRoute(id string) bool { return strings.HasPrefix(id, "hop/") || strings.HasPrefix(id, "route/") }
func lan(ip string) bool {
	a, e := netip.ParseAddr(ip)
	return e == nil && (a.IsPrivate() || a.IsLinkLocalUnicast())
}
func loop(ip string) bool { a, _ := netip.ParseAddr(ip); return a.Unmap().IsLoopback() }

// View retains the raw observations for future manual mounts; displayed nodes keep their representative's ID.
func (g Graph) View(locals map[string]bool) Graph {
	return g.ViewForLink(locals, "")
}
func (g Graph) ViewForLink(locals map[string]bool, wifiGateway string) Graph {
	v := Graph{Cursor: g.Cursor, Nodes: map[string]Node{}, Hints: []string{}, HintIDs: []string{}}
	v.Nodes[localRoot] = Node{ID: localRoot, Label: "本机", Evidence: "当前电脑"}
	ids := make([]string, 0, len(g.Nodes))
	for id, n := range g.Nodes {
		if !serviceOnly(n) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	score := func(n Node) int {
		s := 0
		if !isRoute(n.ID) {
			s += 4
		}
		if n.Evidence == "本地接入点" || strings.HasPrefix(n.Label, "网关 /") {
			s += 8
		}
		if n.Manual {
			s += 16
		}
		return s
	}
	winners := map[string]string{}
	for _, id := range ids {
		n := g.Nodes[id]
		a, e := netip.ParseAddr(n.IP)
		if e != nil || loop(n.IP) {
			continue
		}
		ip := a.Unmap().String()
		old := winners[ip]
		if old == "" || score(n) > score(g.Nodes[old]) {
			winners[ip] = id
		}
	}
	alias := map[string]string{}
	for _, id := range ids {
		n := g.Nodes[id]
		alias[id] = id
		parts := strings.SplitN(id, "/", 3)
		if loop(n.IP) || (isRoute(id) && len(parts) > 1 && loop(parts[1])) {
			alias[id] = ""
			continue
		}
		if a, e := netip.ParseAddr(n.IP); e == nil {
			ip := a.Unmap().String()
			alias[id] = winners[ip]
			if locals[ip] {
				alias[id] = localRoot
			}
		}
	}
	// Collapse only adjacent unknown hops on a single route, never a responding router.
	counts := map[string]int{}
	for _, id := range ids {
		n := g.Nodes[id]
		if alias[id] == "" || !strings.HasPrefix(id, "hop/") || !n.Fog {
			continue
		}
		first := id
		for i := 0; i < 65; i++ {
			p := g.Nodes[g.Nodes[first].Parent]
			if !strings.HasPrefix(p.ID, "hop/") || !p.Fog {
				break
			}
			first = p.ID
		}
		alias[id] = first
		counts[first]++
	}
	for _, id := range ids {
		if alias[id] != id || id == localRoot {
			continue
		}
		n := g.Nodes[id]
		n.Label = discovery.CleanDeviceName(n.Label)
		if n.Label == "" {
			n.Label = n.IP
		}
		n.Peer = ""
		n.Parent = alias[n.Parent]
		if n.Parent == "" || n.Parent == id {
			n.Parent = localRoot
		}
		if counts[id] > 0 {
			n.Label = fmt.Sprintf("未知跳点 ×%d", counts[id])
			n.IP = ""
		}
		if strings.HasPrefix(id, "segment/") || strings.HasPrefix(id, "fog/") {
			n.Label = "未知连接设备（可能接在傻瓜交换机或 Wi-Fi 下）"
			n.Evidence = "同一接入口下的设备"
			if wifiGateway != "" && g.Nodes[n.Parent].IP == wifiGateway {
				n.Label = "同一路由器 / Wi-Fi 下其他设备"
				n.Evidence = "未发现二层管理协议"
			}
		}
		n.External = isRoute(id) && !lan(n.IP)
		v.Nodes[id] = n
	}
	for _, id := range ids {
		n := v.Nodes[id]
		if n.ID == "" {
			continue
		}
		if v.cycle(n.ID, n.Parent) {
			n.Parent = localRoot
			v.Nodes[id] = n
		}
	}
	// A private address can be an upstream router. Follow the measured hop
	// sequence back to the gateway rather than inferring direction from IP class.
	for _, id := range ids {
		hop := g.Nodes[id]
		if !strings.HasPrefix(id, "hop/") {
			continue
		}
		dst := alias[id]
		n, ok := v.Nodes[dst]
		if !ok || dst == localRoot || n.Manual || strings.HasPrefix(n.Label, "网关 /") {
			continue
		}
		parent := hop.Parent
		prev := alias[parent]
		for limit := 0; parent != "" && prev == dst && limit < 65; limit++ {
			parent = g.Nodes[parent].Parent
			prev = alias[parent]
			if parent == hop.Parent {
				break
			}
		}
		if prev == "" || prev == dst {
			continue
		}
		for at, limit := parent, 0; strings.HasPrefix(at, "hop/") && limit < 65; limit++ {
			anchor := v.Nodes[alias[at]]
			if strings.HasPrefix(anchor.Label, "网关 /") {
				if !n.Uplink && !v.cycle(dst, prev) {
					n.Uplink = true
					n.External = !lan(n.IP)
					n.Parent = prev
					v.Nodes[dst] = n
				}
				break
			}
			at = g.Nodes[at].Parent
		}
	}

	hint := map[string]int{}
	for _, n := range v.Nodes {
		p := v.Nodes[n.Parent]
		if lan(n.IP) && p.Fog && !isRoute(p.ID) && (p.IP == "" || lan(p.IP)) {
			hint[p.ID]++
		}
	}
	children := map[string]int{}
	for _, n := range v.Nodes {
		children[n.Parent]++
	}
	// Removing a leaf group can also empty its historical anchor.
	for id := range v.Nodes {
		for children[id] == 0 {
			n, ok := v.Nodes[id]
			if !ok || !n.Fog || !(strings.HasPrefix(id, "segment/") || strings.HasPrefix(id, "fog/") || strings.HasPrefix(id, "link/")) {
				break
			}
			delete(v.Nodes, id)
			id = n.Parent
			children[id]--
		}
	}
	for _, id := range ids {
		if hint[id] > 0 {
			v.Hints = append(v.Hints, fmt.Sprintf("去「%s」附近插线再扫，这里有 %d 台内网设备。", v.Nodes[id].Label, hint[id]))
			v.HintIDs = append(v.HintIDs, id)
		}
	}
	return v
}
