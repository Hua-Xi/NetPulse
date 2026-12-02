// Package topology merges logical field observations with physical switch evidence.
package topology

import (
	"net"
	"net/netip"
	"netpulse.mobile/internal/mactrace"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Graph site.Graph
type Node = site.Node

func loop(s string) bool { a, e := netip.ParseAddr(s); return e == nil && a.Unmap().IsLoopback() }
func Key(scope, ip, mac string) string {
	if ip, err := netip.ParseAddr(ip); err == nil {
		return "ip/" + ip.Unmap().String()
	}
	if a, e := net.ParseMAC(mac); e == nil && len(a) == 6 {
		return "mac/" + a.String()
	}
	return scope + "/" + ip
}
func (g *Graph) Add(n Node) {
	if n.ID == "" || loop(n.IP) || (n.Parent != "" && g.Nodes[n.Parent].ID == "") {
		return
	}
	if g.Nodes == nil {
		g.Nodes = map[string]Node{}
	}
	old, ok := g.Nodes[n.ID]
	if !ok && len(g.Nodes) >= 16000 {
		return
	}
	if ok {
		if n.NetworkKey == "" {
			n.NetworkKey = old.NetworkKey
		}
		n.External = n.External || old.External
		n.Fog = n.Fog || old.Fog
		if n.Peer == "" {
			n.Peer = old.Peer
		}
		if strings.HasPrefix(old.Parent, "port/") && !strings.HasPrefix(n.Parent, "port/") {
			n.Parent = old.Parent
		}
		if old.Manual {
			n.Manual = true
			n.Parent = old.Parent
		}
		if n.Label == "" || n.Label == n.IP {
			if old.Label != "" {
				n.Label = old.Label
			}
		}
		if n.IP == "" {
			n.IP = old.IP
		}
		if n.MAC == "" {
			n.MAC = old.MAC
		}
		if !strings.Contains(old.Evidence, n.Evidence) && len(old.Evidence) < 384 {
			n.Evidence = strings.Trim(strings.Join([]string{old.Evidence, n.Evidence}, " · "), " ·")
		} else {
			n.Evidence = old.Evidence
		}
	}
	if n.Parent == n.ID || g.cycle(n.ID, n.Parent) {
		n.Parent = old.Parent
	}
	g.Nodes[n.ID] = n
}
func (g Graph) cycle(child, parent string) bool {
	for i := 0; parent != ""; i++ {
		if parent == child || i > len(g.Nodes) {
			return true
		}
		parent = g.Nodes[parent].Parent
	}
	return false
}

const root = "this-computer"
const gatewayEvidence = "当前接口报告的本地网关"

func addRoot(g *Graph) { g.Add(Node{ID: root, Label: "本机", Evidence: "现场视图"}) }
func index(g Graph) map[string]string {
	keys := map[string]string{}
	ids := make([]string, 0, len(g.Nodes))
	for id := range g.Nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := g.Nodes[id]
		if n.IP != "" {
			keys[n.IP] = id
		}
		if n.MAC != "" {
			keys[strings.ToLower(n.MAC)] = id
		}
	}
	return keys
}

type route struct {
	prefix  netip.Prefix
	gateway string
}

func fieldPrefix(link network.Interface) netip.Prefix {
	ip, err := netip.ParseAddr(link.IP)
	if err != nil || !ip.Is4() || (!ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast()) ||
		link.Prefix <= 0 || link.Transport == "cellular" || link.Transport == "vpn" {
		return netip.Prefix{}
	}
	return netip.PrefixFrom(ip, link.Prefix).Masked()
}

func routesFor(links network.Links) []route {
	var result []route
	for _, link := range links.Interfaces {
		prefix := fieldPrefix(link)
		gw, err := netip.ParseAddr(link.Gateway)
		if prefix.IsValid() && err == nil && gw.Is4() && gw.IsGlobalUnicast() && gw.String() != link.IP {
			result = append(result, route{prefix, gw.String()})
		}
	}
	return result
}
func coveringRoute(ip string, routes []route) route {
	a, e := netip.ParseAddr(ip)
	if e != nil {
		return route{}
	}
	best := -1
	var choice route
	for _, r := range routes {
		if !r.prefix.Contains(a.WithZone("")) {
			continue
		}
		if r.prefix.Bits() > best {
			best = r.prefix.Bits()
			choice = r
		} else if r.prefix.Bits() == best && choice.gateway != r.gateway {
			choice = route{}
		}
	}
	return choice
}
func role(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "交换机", "switch", "managed switch":
		return "switch"
	case "nvr", "录像机", "网络录像机", "硬盘录像机":
		return "nvr"
	case "摄像机", "摄像头", "ipc", "camera", "ip camera":
		return "camera"
	}
	return ""
}

// Build groups inventory by the most specific observed local route. Only a
// uniquely classified device can be a suggested logical parent on that subnet.
func Build(p site.Package, links network.Links) Graph {
	return BuildWithNeighbors(p, links, nil)
}

func BuildWithNeighbors(p site.Package, links network.Links, neighbors []network.ARPNeighbor) Graph {
	g := Graph(p.Graph)
	addRoot(&g)
	known := index(g)
	routes := routesFor(links)
	for _, r := range routes {
		if known[r.gateway] == "" {
			known[r.gateway] = Key("", r.gateway, "")
		}
		g.Add(Node{ID: known[r.gateway], Parent: root, IP: r.gateway, Label: "网关 / " + r.gateway, Evidence: gatewayEvidence})
	}
	local := map[string]bool{}
	for _, a := range links.Interfaces {
		local[a.IP] = true
	}
	type item struct {
		site.Device
		source string
	}
	devices := map[string]item{}
	for _, scan := range p.Scans {
		for _, d := range scan.Devices {
			if d.SeenOnline() {
				devices[d.IP] = item{d, "现场扫描"}
			}
		}
	}
	for _, a := range p.Assets {
		device := a.Device
		if a.Name != "" {
			device.Name = a.Name
		}
		devices[device.IP] = item{device, "现场资产"}
	}
	prefixes := map[string][]netip.Prefix{}
	for _, link := range links.Interfaces {
		if prefix := fieldPrefix(link); prefix.IsValid() {
			prefixes[link.Name] = append(prefixes[link.Name], prefix)
		}
	}
	for _, neighbor := range neighbors {
		if _, known := devices[neighbor.IP]; known {
			continue
		}
		ip, err := netip.ParseAddr(neighbor.IP)
		if err != nil || !ip.Is4() {
			continue
		}
		for _, prefix := range prefixes[neighbor.Interface] {
			if prefix.Contains(ip) {
				devices[neighbor.IP] = item{site.Device{IP: neighbor.IP, MAC: neighbor.MAC}, "本机 ARP"}
				break
			}
		}
	}
	type choices struct{ switches, recorders []string }
	options := map[route]*choices{}
	ids := make([]string, 0, len(devices))
	for ip, d := range devices {
		if ip == "" || local[ip] || loop(ip) || network.ServiceName(d.Name) && d.MAC == "" && d.Kind == "" {
			continue
		}
		ids = append(ids, ip)
		if known[ip] == "" {
			known[ip] = Key("", ip, d.MAC)
		}
		r := coveringRoute(ip, routes)
		gw := r.gateway
		if gw == "" {
			continue
		}
		c := options[r]
		if c == nil {
			c = &choices{}
			options[r] = c
		}
		if gw == ip {
			continue
		}
		switch role(d.Kind) {
		case "switch":
			c.switches = append(c.switches, known[ip])
		case "nvr":
			c.recorders = append(c.recorders, known[ip])
		}
	}
	// Add possible parents first. A stable IP order also keeps capacity cutoffs deterministic.
	priority := func(ip string) int {
		switch role(devices[ip].Kind) {
		case "switch":
			return 0
		case "nvr":
			return 1
		}
		return 2
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := priority(ids[i]), priority(ids[j])
		if a != b {
			return a < b
		}
		return ids[i] < ids[j]
	})
	for _, ip := range ids {
		d := devices[ip]
		id := known[ip]
		parent := root
		r := coveringRoute(ip, routes)
		gw := r.gateway
		old := g.Nodes[id]
		if old.Manual || strings.HasPrefix(old.Parent, "port/") || old.ID != "" && old.Parent != root && !strings.Contains(old.Evidence, "物理端口待核对") {
			continue
		}
		label := network.CleanDeviceName(d.Name)
		if label == "" {
			label = ip
		}
		ev := d.source + " · 物理端口待核对"
		if gw != "" {
			if gw == ip {
				continue
			}
			parent = known[gw]
			kind := role(d.Kind)
			c := options[r]
			if kind == "camera" && len(c.recorders) == 1 {
				parent = c.recorders[0]
				ev += " · 按同网段唯一录像机推测归属"
			} else if kind != "switch" && len(c.switches) == 1 {
				parent = c.switches[0]
				ev += " · 按同网段唯一交换机推测归属"
			} else {
				ev += " · 与现场网关同网段"
			}
		} else if old.ID != "" {
			continue
		}
		g.Add(Node{ID: id, IP: ip, MAC: d.MAC, Label: label, Parent: parent, Evidence: ev})
		// Recompute logical evidence when another candidate appears.
		if n := g.Nodes[id]; n.ID != "" && n.Parent == parent {
			n.Evidence = ev
			g.Nodes[id] = n
		}
	}
	return g
}

type Link struct{ LocalPort, RemotePort, Name, MAC, IP string }

func MergeLLDP(g *Graph, target, systemName string, neighbors []Link) {
	addRoot(g)
	known := index(*g)
	sw := known[target]
	if sw == "" {
		sw = Key("", target, "")
	}
	old := g.Nodes[sw]
	parent := old.Parent
	if parent == "" {
		parent = root
	}
	if systemName == "" {
		systemName = target
	}
	g.Add(Node{ID: sw, IP: target, Label: systemName, Parent: parent, Evidence: "SNMP 系统信息"})
	latest := time.Now().UTC().Format(time.RFC3339)
	portsPerPeer := map[string]map[string]bool{}
	identity := func(n Link) string {
		if n.IP != "" {
			return n.IP
		}
		return strings.ToLower(n.MAC)
	}
	for _, n := range neighbors {
		k := identity(n)
		if k == "" || n.LocalPort == "" {
			continue
		}
		if portsPerPeer[k] == nil {
			portsPerPeer[k] = map[string]bool{}
		}
		portsPerPeer[k][n.LocalPort] = true
	}
	for i, n := range neighbors {
		if n.LocalPort == "" {
			continue
		}
		port := "port/" + sw + "/" + n.LocalPort
		g.Add(Node{ID: port, Label: n.LocalPort, Parent: sw, Evidence: "LLDP 本地端口"})
		if g.Nodes[port].ID == "" {
			continue
		}
		id := known[n.IP]
		if id == "" {
			id = known[strings.ToLower(n.MAC)]
		}
		if id == "" {
			if n.IP != "" || n.MAC != "" {
				id = Key(port, n.IP, n.MAC)
			} else {
				id = "lldp/" + port + "/" + strconv.Itoa(i)
			}
		}
		if id == sw {
			continue
		}
		label := n.Name
		if label == "" {
			label = n.IP
		}
		if label == "" {
			label = n.MAC
		}
		if label == "" {
			label = "LLDP 邻居"
		}
		ev := "LLDP 邻居 · " + latest
		if n.RemotePort != "" {
			ev += " · 对端 " + n.RemotePort
		}
		// A reciprocal observation would create a cycle; preserve that observation on the port.
		oldParent := g.Nodes[id].Parent
		sameSwitchMove := g.Nodes[oldParent].Parent == sw && len(portsPerPeer[identity(n)]) == 1
		if g.cycle(id, port) || (strings.HasPrefix(oldParent, "port/") && oldParent != port && !sameSwitchMove) {
			portNode := g.Nodes[port]
			portNode.Peer = id
			portNode.Evidence = ev
			g.Nodes[port] = portNode
			continue
		}
		g.Add(Node{ID: id, IP: n.IP, MAC: n.MAC, Label: label, Parent: port, Evidence: ev})
		if node := g.Nodes[id]; node.Parent == port && !node.Manual {
			node.Evidence = ev
			g.Nodes[id] = node
		}
		if pn := g.Nodes[port]; pn.Peer == id {
			pn.Peer = ""
			g.Nodes[port] = pn
		}
		if n.IP != "" {
			known[n.IP] = id
		}
		if n.MAC != "" {
			known[strings.ToLower(n.MAC)] = id
		}
	}
}

// MergeFDB annotates known endpoint identities only. A MAC learned on one
// access port locates forwarding toward that device, not necessarily a direct cable.
func MergeFDB(g *Graph, target string, observed []mactrace.Endpoint) {
	sw := index(*g)[target]
	if sw == "" || len(observed) == 0 {
		return
	}
	unique := map[string]string{}
	hasChildren := map[string]bool{}
	for id, node := range g.Nodes {
		if node.Parent != "" {
			hasChildren[node.Parent] = true
		}
		m := site.UnicastMAC(node.MAC)
		if m == "" || node.IP == "" {
			continue
		}
		if _, found := unique[m]; found {
			unique[m] = ""
		} else {
			unique[m] = id
		}
	}
	stamp := time.Now().UTC().Format(time.RFC3339)
	for _, e := range observed {
		id := unique[e.MAC]
		if id == "" || id == sw || hasChildren[id] || e.Port == "" {
			continue
		}
		node := g.Nodes[id]
		if node.Manual || strings.Contains(node.Evidence, "LLDP") || strings.Contains(node.Evidence, "本地网关") {
			continue
		}
		port := "port/" + sw + "/" + e.Port
		if strings.HasPrefix(node.Parent, "port/") && g.Nodes[node.Parent].Parent != sw {
			continue
		}
		g.Add(Node{ID: port, Parent: sw, Label: e.Port, Evidence: "FDB 桥端口"})
		if g.Nodes[port].ID == "" || g.cycle(id, port) {
			continue
		}
		node.Parent = port
		node.Evidence = "FDB 单一 MAC 学习 · " + stamp + " · 经此端口转发，直连待核对"
		g.Nodes[id] = node
	}
}
