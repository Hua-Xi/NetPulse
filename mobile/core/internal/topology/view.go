package topology

import (
	"net/netip"
	"time"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

// FieldView keeps saved observations intact while showing the IPv4 field topology.
func FieldView(graph Graph, links network.Links) Graph { return fieldView(graph, links, false) }

func fieldView(graph Graph, links network.Links, history bool) Graph {
	gateways := map[string]bool{}
	for _, route := range routesFor(links) {
		gateways[route.gateway] = true
	}
	locals := map[string]bool{}
	for _, link := range links.Interfaces {
		locals[link.IP] = true
	}
	view := graph
	view.Nodes = make(map[string]Node, len(graph.Nodes))
	for id, n := range graph.Nodes {
		ip, _ := netip.ParseAddr(n.IP)
		if n.External || ip.Is6() || locals[n.IP] {
			continue
		}
		if !history && !n.Manual && n.Evidence == gatewayEvidence && !gateways[n.IP] {
			continue
		}
		if network.ServiceName(n.Label) && n.MAC == "" {
			continue
		}
		if label := network.CleanDeviceName(n.Label); label != "" {
			n.Label = label
		} else {
			n.Label = n.IP
		}
		view.Nodes[id] = n
	}
	for id, n := range view.Nodes {
		parent := n.Parent
		for n.Parent != "" && view.Nodes[n.Parent].ID == "" {
			n.Parent = graph.Nodes[n.Parent].Parent
		}
		if n.Parent == "" && id != root {
			n.Parent = root
		}
		if parent != "" && n.Parent != parent {
			n.Manual = false
			n.Evidence = "直接上级未显示 · " + n.Evidence
		}
		if view.Nodes[n.Peer].ID == "" {
			n.Peer = ""
		}
		view.Nodes[id] = n
	}
	return view
}

// ActivePrefix selects the current field link from Android's active-first list.
// The mobile-data uplink remains separate from Wi-Fi and wired inventory.
func ActivePrefix(links network.Links) netip.Prefix {
	prefix, _ := activeNetwork(links)
	return prefix
}

func NetworkKey(links network.Links) string {
	prefix, id := activeNetwork(links)
	if id == "" {
		return ""
	}
	return prefix.String() + "@" + id
}

func activeNetwork(links network.Links) (netip.Prefix, string) {
	var fallback netip.Prefix
	var fallbackID string
	for _, a := range links.Interfaces {
		p := fieldPrefix(a)
		if !p.IsValid() {
			continue
		}
		if a.Transport == "wifi" || a.Transport == "ethernet" {
			return p, a.NetworkID
		}
		if !fallback.IsValid() {
			fallback, fallbackID = p, a.NetworkID
		}
	}
	return fallback, fallbackID
}

func VisibleGraph(p site.Package, links network.Links, neighbors []network.ARPNeighbor, history bool) Graph {
	prefix := ActivePrefix(links)
	if history {
		return fieldView(BuildWithNeighbors(p, links, neighbors), links, true)
	}
	if !prefix.IsValid() {
		graph := Graph{}
		addRoot(&graph)
		return graph
	}
	cleared := p.Graph.ClearedAt[prefix.String()]
	key := NetworkKey(links)
	if key != "" {
		if clearKey := p.Graph.ClearedAt[key]; clearKey != "" {
			cleared = clearKey
		}
		p.Graph = scopeGraph(p.Graph, key)
		_, id := activeNetwork(links)
		var current []network.Interface
		for _, link := range links.Interfaces {
			if link.NetworkID == id {
				current = append(current, link)
			}
		}
		links.Interfaces = current
		var assets []site.Asset
		for _, asset := range p.Assets {
			if asset.NetworkKey == key {
				assets = append(assets, asset)
			}
		}
		var scans []site.Scan
		for _, scan := range p.Scans {
			if scan.NetworkKey == key {
				scans = append(scans, scan)
			}
		}
		p.Assets, p.Scans = assets, scans
	}
	if cutoff := site.ObservationTime(cleared); !cutoff.IsZero() {
		neighbors = nil
		p.Assets = filterAfter(p.Assets, cutoff, func(a site.Asset) string { return a.Seen })
		p.Scans = filterAfter(p.Scans, cutoff, func(s site.Scan) string { return s.Time })
		retainPeerSurveys(&p.Graph, p.Scans, true)
	}
	view := FieldView(BuildWithNeighbors(p, links, neighbors), links)
	inScope := func(n Node) bool {
		ip, err := netip.ParseAddr(n.IP)
		return err == nil && prefix.Contains(ip)
	}
	keep := map[string]bool{root: true}
	for id, n := range view.Nodes {
		if inScope(n) {
			keep[id] = true
			continue
		}
		if n.IP == "" {
			// A port is meaningful only if it is anchored to a device on this network.
			for parent := view.Nodes[n.Parent]; parent.ID != "" && parent.IP == ""; parent = view.Nodes[parent.Parent] {
				n.Parent = parent.Parent
			}
			keep[id] = inScope(view.Nodes[n.Parent])
		}
	}
	for id, n := range view.Nodes {
		if !keep[id] {
			delete(view.Nodes, id)
			continue
		}
		if n.Parent != "" && !keep[n.Parent] {
			n.Parent, n.Manual = root, false
			n.Evidence = "直接上级未显示 · " + n.Evidence
		}
		if !keep[n.Peer] {
			n.Peer = ""
		}
		view.Nodes[id] = n
	}
	return view
}

func filterAfter[T any](items []T, cutoff time.Time, timestamp func(T) string) []T {
	var out []T
	for _, item := range items {
		if site.ObservationTime(timestamp(item)).After(cutoff) {
			out = append(out, item)
		}
	}
	return out
}

func scopeGraph(graph site.Graph, key string) site.Graph {
	visible := site.Graph{Nodes: make(map[string]site.Node)}
	for id, node := range graph.Nodes {
		if id == root || node.NetworkKey == key {
			visible.Nodes[id] = node
		}
	}
	for id, node := range visible.Nodes {
		if node.Parent != "" && visible.Nodes[node.Parent].ID == "" {
			node.Parent, node.Manual = root, false
		}
		if visible.Nodes[node.Peer].ID == "" {
			node.Peer = ""
		}
		visible.Nodes[id] = node
	}
	return visible
}
