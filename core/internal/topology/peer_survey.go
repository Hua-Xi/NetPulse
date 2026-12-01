package topology

import (
	"fmt"
	"net/netip"
	"strings"

	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

const peerGroupPrefix = "peer-survey/"

// RecordPeerSurvey stores address-bearing observations as a normal site/1 snapshot.
// MAC-only sources sit under a labelled observation group; this parent identifies
// the capture point, not the device's physical uplink.
func RecordPeerSurvey(p *site.Package, links network.Links, peer string, scan site.Scan, result lanlink.ProbeResult) {
	prefix := ActivePrefix(links)
	if !prefix.IsValid() {
		return
	}
	g := Graph(p.Graph)
	addRoot(&g)
	pc := Key("", peer, "")
	g.Add(Node{ID: pc, IP: peer, Parent: root, NetworkKey: scan.NetworkKey, Label: "配对电脑 " + peer, Evidence: "局域网配对已验证"})
	scan.Devices = []site.Device{{IP: peer, Kind: "委托观测点", State: "up"}}
	group := peerGroupPrefix + scan.ID
	label := "二层雷达"
	if result.Action == "dhcp_rogue" {
		label = "DHCP 响应"
	}
	g.Add(Node{ID: group, Parent: pc, Label: label + "观测", Evidence: "电脑选定网卡的采集结果", NetworkKey: scan.NetworkKey, Fog: true})
	add := func(mac, vendor, observation string) {
		m := site.UnicastMAC(mac)
		if m == "" {
			return
		}
		g.Add(Node{ID: group + "/" + m, Parent: group, MAC: m, Label: strings.TrimSpace(vendor + " " + m), Evidence: observation, NetworkKey: scan.NetworkKey})
	}
	for _, v := range result.Report.Top {
		if v.Frames > 0 {
			add(v.MAC, v.Vendor, fmt.Sprintf("源 MAC · %d 帧", v.Frames))
		}
	}
	for _, v := range result.Report.Bridges {
		add(v.MAC, v.Vendor, "生成树 BPDU · "+v.Event)
	}
	seen := map[string]bool{peer: true}
	for _, v := range result.Report.Offers {
		ip, err := netip.ParseAddr(v.Server)
		if err != nil || !prefix.Contains(ip) || !ip.IsGlobalUnicast() || seen[ip.String()] {
			continue
		}
		seen[ip.String()] = true
		scan.Devices = append(scan.Devices, site.Device{IP: ip.String(), Kind: "DHCP 服务", Name: "DHCP " + ip.String(), State: "up"})
		// A relaying router may own the Ethernet source; do not assign its MAC to the server.
		add(v.MAC, v.Vendor, "DHCP Offer 帧源 · 服务器标识 "+ip.String())
	}
	scan.Source = "电脑委托 · " + label
	p.Scans = append(p.Scans, scan)
	site.SortScans(p.Scans)
	if len(p.Scans) > 50 {
		p.Scans = p.Scans[len(p.Scans)-50:]
	}
	p.Graph = site.Graph(g)
	retainPeerSurveys(&p.Graph, p.Scans, false)
}

// Preserve the most recent observation of each kind on each capture point.
// With a clear cutoff, only groups backed by a newer snapshot are eligible.
func retainPeerSurveys(g *site.Graph, scans []site.Scan, only bool) {
	latest := map[string]string{}
	for _, s := range scans {
		if strings.HasPrefix(s.Source, "电脑委托 · ") && len(s.Devices) > 0 {
			latest[s.NetworkKey+"/"+s.Scope+"/"+s.Devices[0].IP+"/"+s.Source] = peerGroupPrefix + s.ID
		}
	}
	keep := map[string]bool{}
	for _, group := range latest {
		keep[group] = true
	}
	nodes := map[string]site.Node{}
	for id, n := range g.Nodes {
		if tail, ok := strings.CutPrefix(id, peerGroupPrefix); ok {
			sample, _, _ := strings.Cut(tail, "/")
			if keep[peerGroupPrefix+sample] {
				nodes[id] = n
			}
		} else if !only {
			nodes[id] = n
		}
	}
	if only && len(nodes) > 0 {
		nodes[root] = Node{ID: root, Label: "本机", Evidence: "现场视图"}
		for group := range keep {
			if n, ok := nodes[group]; ok {
				if pc, found := g.Nodes[n.Parent]; found {
					pc.Parent = root
					nodes[pc.ID] = pc
				}
			}
		}
	}
	for id, n := range nodes {
		if n.Parent != "" && nodes[n.Parent].ID == "" {
			n.Parent = root
			n.Manual = false
			nodes[id] = n
		}
	}
	g.Nodes = nodes
}
