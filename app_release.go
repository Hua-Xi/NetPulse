package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net"
	"net/netip"
	"netpulse/internal/baseline"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"netpulse/internal/toolbox"
	"netpulse/internal/topology"
	"os"
	"sort"
	"strings"
)

func (a *App) Attendance(ids []string) (inventory.Matrix, error) {
	m, e := a.attendance(a.ctx, ids)
	if e == nil {
		a.mu.Lock()
		a.matrixIDs = append([]string(nil), ids...)
		a.mu.Unlock()
	}
	return m, e
}
func (a *App) attendance(ctx context.Context, ids []string) (inventory.Matrix, error) {
	if len(ids) < 2 || len(ids) > 8 {
		return inventory.Matrix{}, errors.New("请选择 2–8 条快照")
	}
	var reports []scanner.Report
	for _, id := range ids {
		r, e := a.store.Scan(ctx, id)
		if e != nil {
			return inventory.Matrix{}, e
		}
		reports = append(reports, r)
	}
	assets, e := a.store.Assets(ctx)
	if e != nil {
		return inventory.Matrix{}, e
	}
	return inventory.Attendance(reports, assets)
}
func (a *App) ExportAttendance(ids []string, format string) (string, error) {
	m, e := a.attendance(a.ctx, ids)
	if e != nil {
		return "", e
	}
	b, e := inventory.ExportMatrix(m, format)
	if e != nil {
		return "", e
	}
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{DefaultFilename: "NetPulse-扫描出席矩阵." + format, Filters: []runtime.FileFilter{{DisplayName: format, Pattern: "*." + format}}})
	if p == "" || e != nil {
		return "", e
	}
	return p, os.WriteFile(p, b, 0600)
}
func (a *App) LocalPorts() ([]toolbox.Port, error)    { return toolbox.LocalPorts(a.ctx) }
func (a *App) LocalHosts() ([]toolbox.Mapping, error) { return toolbox.LocalHosts() }
func (a *App) CalculateSubnet(ip string, bits int) (toolbox.Network, error) {
	// A blank optional field in the Wails form is sent as -1.
	if bits == -1 {
		return toolbox.CIDR(ip, nil)
	}
	return toolbox.CIDR(ip, &bits)
}
func (a *App) FormatMAC(s string) (toolbox.Formats, error) { return toolbox.MAC(s) }
func (a *App) WakeDevice(mac string, confirmed bool) error {
	if !confirmed {
		return errors.New("请确认唤醒目标")
	}
	return toolbox.Wake(a.ctx, mac)
}
func (a *App) SaveHealth(ips []string) (baseline.Snapshot, error) {
	r, e := baseline.Capture(a.ctx, a.store, ips)
	if e != nil {
		return r, e
	}
	return r, a.store.PutDocument(a.ctx, "health", "current", r)
}
func (a *App) HealthSaved() (baseline.Snapshot, error) {
	var r baseline.Snapshot
	e := a.store.Document(a.ctx, "health", "current", &r)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	return r, e
}
func (a *App) CompareHealth() (baseline.Diff, error) { return baseline.Verify(a.ctx, a.store) }
func (a *App) getGraph(ctx context.Context) (topology.Graph, error) {
	var g topology.Graph
	e := a.store.Document(ctx, "topology", "graph", &g)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	g.NormalizeGroups()
	return g, e
}
func (a *App) MountNode(child, parent string) error {
	return a.editMounts(func(g *topology.Graph) error { return g.Mount(child, parent) })
}
func (a *App) ResetTopologyMount(child string, all bool) error {
	return a.editMounts(func(g *topology.Graph) error { return g.ResetMounts(child, all) })
}
func (a *App) editMounts(edit func(*topology.Graph) error) error {
	a.topoMu.Lock()
	defer a.topoMu.Unlock()
	g, e := a.getGraph(a.ctx)
	if e != nil {
		return e
	}
	if e = edit(&g); e != nil {
		return e
	}
	view := a.siteTopology(a.ctx, g)
	g.Hints, g.HintIDs = view.Hints, view.HintIDs
	return a.store.PutDocument(a.ctx, "topology", "graph", g)
}
func (a *App) PhotoMap() (topology.Map, error) {
	var m topology.Map
	e := a.store.Document(a.ctx, "topology", "map", &m)
	if errors.Is(e, sql.ErrNoRows) {
		e = nil
	}
	return m, e
}
func (a *App) SavePhotoMap(m topology.Map) error {
	if e := m.Validate(); e != nil {
		return e
	}
	return a.store.PutDocument(a.ctx, "topology", "map", m)
}
func (a *App) PinStatus() ([]baseline.Reading, error) {
	m, e := a.PhotoMap()
	if e != nil {
		return nil, e
	}
	var ips []string
	for _, p := range m.Pins {
		ips = append(ips, p.IP)
	}
	return baseline.Measure(a.ctx, ips, 64)
}
func local(n envcheck.Adapter, ip string) bool {
	v, e := netip.ParseAddr(ip)
	if e != nil {
		return false
	}
	for _, addr := range n.Addresses {
		if p, e := netip.ParsePrefix(addr); e == nil && p.Contains(v) {
			return true
		}
	}
	return false
}
func (a *App) graphUpdate(ctx context.Context, r scanner.Report, round discovery.Result, refresh bool) (topology.Graph, error) {
	a.topoMu.Lock()
	defer a.topoMu.Unlock()
	g, e := a.getGraph(ctx)
	if e != nil {
		return g, e
	}
	ads := envcheck.Check("").Interfaces
	for _, nic := range ads {
		if !nic.Up || round.Index != 0 && round.Index != nic.Index {
			continue
		}
		scope := nic.Name
		var gw string
		for _, v := range nic.Gateways {
			if p, e := netip.ParseAddr(v); e == nil && p.Is4() && !p.IsUnspecified() {
				gw = v
				break
			}
		}
		arp, _ := envcheck.ARPForInterface(ctx, nic.Index)
		gwMAC := arp[gw]
		if refresh {
			for ip, mac := range arp {
				if v, e := netip.ParseAddr(ip); e == nil && v.IsGlobalUnicast() {
					g.Observe(scope, gw, gwMAC, ip, mac, ip, "本机 ARP", false)
				}
			}
		}
		linkPort := ""
		for _, d := range round.Devices {
			protocol := strings.Join(d.Protocols, " / ")
			if d.Port == "" || d.MAC == "" || (!strings.Contains(protocol, "LLDP") && !strings.Contains(protocol, "CDP")) {
				continue
			}
			g.Observe(scope, gw, gwMAC, d.IP, d.MAC, d.Model, protocol, false)
			key := topology.Key(scope, d.IP, d.MAC)
			port := "port/" + key + "/" + d.Port
			g.Add(topology.Node{ID: port, Parent: key, Label: d.Model + " " + d.Port, Evidence: "邻居通告的端口，具体下联待现场核实", Fog: true})
			if linkPort == "" {
				linkPort = port
			} else if linkPort != port {
				linkPort = "ambiguous"
			}
		}
		for _, d := range round.Devices {
			evidence := strings.Join(d.Protocols, " / ")
			port := linkPort
			if strings.Contains(evidence, "LLDP") || strings.Contains(evidence, "CDP") {
				port = ""
			}
			g.Observe(scope, gw, gwMAC, d.IP, d.MAC, d.Model, evidence+" "+d.Port, !d.SameSubnet && d.IP != "", port)
		}
		for _, h := range r.Hosts {
			if h.State == "up" && local(nic, h.Address) {
				g.Observe(scope, gw, gwMAC, h.Address, h.MAC, h.Name, r.Source, false)
			}
		}
	}
	for _, h := range r.Hosts {
		if h.State != "up" {
			continue
		}
		found := false
		for _, n := range ads {
			found = found || local(n, h.Address)
		}
		if !found {
			g.Observe("扫描覆盖范围", "", "", h.Address, h.MAC, h.Name, r.Source, true)
		}
	}
	if refresh {
		// CLI and offline-import observations have no reliable physical port at import time.
		// Keep unmatched devices under an unresolved branch until a shared anchor is observed.
		known := map[string]string{}
		for id, n := range g.Nodes {
			if n.IP != "" {
				if prev := known[n.IP]; prev != "" && prev != id {
					known[n.IP] = "ambiguous"
				} else {
					known[n.IP] = id
				}
			}
		}
		for {
			batch, err := a.store.ScanSequence(ctx, g.Cursor)
			if err != nil {
				return g, err
			}
			for _, ref := range batch {
				r, err := a.store.Scan(ctx, ref.ID)
				if err != nil {
					return g, err
				}
				for _, h := range r.Hosts {
					if h.State != "up" {
						continue
					}
					key := topology.Key("历史快照", h.Address, h.MAC)
					if h.MAC == "" && known[h.Address] != "" {
						key = known[h.Address]
					}
					if _, ok := g.Nodes[key]; ok {
						continue
					}
					g.Observe("历史快照 · 未知接入口", "", "", h.Address, h.MAC, h.Name, r.Source+" "+h.Kind, true)
					if h.MAC != "" {
						known[h.Address] = key
					}
				}
				g.Cursor = ref.Ordinal
			}
			if len(batch) < 50 {
				break
			}
		}
	}
	if refresh && a.manager != nil {
		peers := map[string]string{}
		for id, n := range g.Nodes {
			if n.IP == "" || strings.HasPrefix(id, "hop/") {
				continue
			}
			if prev := peers[n.IP]; prev != "" && prev != id {
				peers[n.IP] = "ambiguous"
			} else {
				peers[n.IP] = id
			}
		}
		hist, e := a.manager.ListHistory()
		if e != nil {
			return g, e
		}
		count := 0
		seenTarget := map[string]bool{}
		for _, rec := range hist {
			if rec.Kind != "mtr" || seenTarget[rec.Target] {
				continue
			}
			s, e := a.manager.Get(rec.ID)
			if e != nil {
				continue
			}
			seenTarget[rec.Target] = true
			if addr, e := netip.ParseAddr(s.Target); e == nil && addr.Unmap().IsLoopback() {
				continue
			}
			parent := "route/" + s.Target
			g.Add(topology.Node{ID: parent, Label: "MTR · " + s.Target, Evidence: "路由观测"})
			for _, h := range s.Hops {
				id := fmt.Sprintf("%s/%d/%s", "hop/"+s.Target, h.TTL, h.Address)
				_, e := netip.ParseAddr(h.Address)
				label := h.Address
				if e != nil {
					label = fmt.Sprintf("未知第 %d 跳", h.TTL)
				}
				peer := peers[h.Address]
				if peer == "ambiguous" {
					peer = ""
				}
				g.Add(topology.Node{ID: id, Label: label, IP: h.Address, Parent: parent, Peer: peer, Fog: e != nil, Evidence: "MTR"})
				parent = id
			}
			count++
			if count >= 8 {
				break
			}
		}
	}
	view := a.siteTopology(ctx, g)
	g.Hints, g.HintIDs = view.Hints, view.HintIDs
	return view, a.store.PutDocument(ctx, "topology", "graph", g)
}
func (a *App) Topology() (topology.Graph, error) {
	return a.graphUpdate(a.ctx, scanner.Report{}, discovery.Result{}, true)
}

func (a *App) siteTopology(ctx context.Context, g topology.Graph) topology.Graph {
	locals := map[string]bool{}
	addrs, _ := net.InterfaceAddrs()
	for _, addr := range addrs {
		if p, e := netip.ParsePrefix(addr.String()); e == nil {
			locals[p.Addr().Unmap().String()] = true
		}
	}
	wifiGateway := ""
	if link, err := envcheck.ActiveLink(); err == nil && link.Wireless {
		wifiGateway = link.Gateway
	}
	view := g.ViewForLink(locals, wifiGateway)
	if len(view.Hints) == 0 {
		return view
	}
	areas := map[string]string{}
	assets, _ := a.store.Assets(ctx)
	for _, asset := range assets {
		if asset.Area != "" {
			areas[asset.Last.Address] = asset.Area
		}
	}
	samples := map[string][]string{}
	for _, n := range view.Nodes {
		ip, e := netip.ParseAddr(n.IP)
		if e != nil || !ip.IsPrivate() {
			continue
		}
		name := ip.String()
		if area := areas[n.IP]; area != "" {
			name = area + " · " + name
		}
		samples[n.Parent] = append(samples[n.Parent], name)
	}
	for i, id := range view.HintIDs {
		examples := samples[id]
		if len(examples) == 0 {
			continue
		}
		sort.Strings(examples)
		if len(examples) > 2 {
			examples = examples[:2]
		}
		view.Hints[i] = "到 " + strings.Join(examples, "、") + " 附近换口补扫。"
	}
	return view
}
