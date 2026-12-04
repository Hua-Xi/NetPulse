package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/baseline"
	"netpulse.mobile/internal/mactrace"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/snmpaudit"
	"netpulse.mobile/internal/topology"
)

type powerPort struct{ target, version, group, port string }
type powerGrant struct {
	point   powerPort
	expires time.Time
}
type fabricSessions struct {
	mu      sync.Mutex
	gen     uint64
	survey  site.Scan
	audited map[powerPort]time.Time
	grants  map[string]powerGrant
}

func (f *fabricSessions) selectGeneration(gen uint64) error {
	if gen < f.gen {
		return errors.New("现场已切换，请重新打开")
	}
	if f.audited == nil || gen != f.gen {
		f.gen = gen
		f.survey = site.Scan{}
		f.audited = map[powerPort]time.Time{}
		f.grants = map[string]powerGrant{}
	}
	return nil
}
func fabricID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return hex.EncodeToString(b[:]), nil
}

func knownScanIPs(p site.Package) []string {
	type observed struct {
		at     time.Time
		online bool
	}
	latest := map[string]observed{}
	add := func(d site.Device, at time.Time) {
		if d.IP == "" {
			return
		}
		var online bool
		switch strings.ToLower(d.State) {
		case "up", "online", "在线":
			online = true
		case "down", "offline", "离线", "neighbor", "unknown":
		default:
			// flapping extends an existing observation and cannot prove a device online.
			return
		}
		if prev, seen := latest[d.IP]; !seen || !at.Before(prev.at) {
			latest[d.IP] = observed{at, online}
		}
	}
	for _, a := range p.Assets {
		add(a.Device, site.ObservationTime(a.Seen))
	}
	for _, s := range p.Scans {
		at := site.ObservationTime(s.Time)
		for _, d := range s.Devices {
			add(d, at)
		}
	}
	var ips []string
	for ip, v := range latest {
		if v.online {
			ips = append(ips, ip)
		}
	}
	sort.Strings(ips)
	return ips
}

func (s *Server) observeFabricSurvey(gen uint64, ds []site.Device, path, scope string, r network.Report, networkKey ...string) error {
	roles := map[[2]string]string{}
	for _, d := range r.Devices {
		if d.Kind != "" {
			roles[[2]string{d.IP, site.UnicastMAC(d.MAC)}] = d.Kind
		}
	}
	for i := range ds {
		ds[i].Kind = roles[[2]string{ds[i].IP, site.UnicastMAC(ds[i].MAC)}]
	}
	id, e := fabricID()
	if e != nil {
		return e
	}
	source := "网段扫描"
	if path == "discover" {
		source = "设备发现"
	}
	if len(r.Warnings) > 0 {
		source += "（部分观测）"
	}
	v := site.Scan{ID: id, Adapter: r.Adapter, LocalIP: r.IP, Complete: r.Completed, Source: source, Time: time.Now().UTC().Format(time.RFC3339Nano), Scope: scope}
	if len(networkKey) != 0 {
		v.NetworkKey = networkKey[0]
	}
	for _, d := range r.Devices {
		state := d.State
		if state == "online" {
			state = "up"
		}
		v.Devices = append(v.Devices, site.Device{Source: inventoryDiscoverySource(d), LinkIPv6: d.LinkIPv6, LinkPort: d.LinkPort, IP: d.IP, MAC: d.MAC, Vendor: d.Vendor, Name: d.Name, State: state, Kind: d.Kind})
	}
	var saved *site.Scan
	for _, device := range v.Devices {
		if device.SeenOnline() || device.State == "flapping" {
			saved = &v
			break
		}
	}
	if r.Adapter != "" && r.Completed {
		saved = &v
	}
	if e = s.store.ObserveScan(gen, ds, saved); e != nil {
		return e
	}
	s.fabric.mu.Lock()
	defer s.fabric.mu.Unlock()
	if e = s.fabric.selectGeneration(gen); e != nil {
		return e
	}
	s.fabric.survey = v
	return nil
}

type fabricRequest struct {
	Matrix    bool            `json:"matrix"`
	Scope     string          `json:"scope"`
	History   bool            `json:"history"`
	SiteID    string          `json:"siteId"`
	Target    string          `json:"target"`
	Version   string          `json:"version"`
	Community string          `json:"community"`
	Peers     []mactrace.Peer `json:"peers"`
	Group     string          `json:"group"`
	Port      string          `json:"port"`
	Ticket    string          `json:"ticket"`
	Confirmed bool            `json:"confirmed"`
	Before    string          `json:"before"`
	After     string          `json:"after"`
	SampleID  string          `json:"sampleId"`
}
type capture struct {
	ID    string `json:"id"`
	At    string `json:"at"`
	Name  string `json:"name"`
	Scope string `json:"scope"`
	Count int    `json:"count"`
}

func info(s site.Scan) capture { return capture{s.ID, s.Time, s.Source, s.Scope, len(s.Devices)} }
func validTarget(raw string) bool {
	a, e := netip.ParseAddr(raw)
	return e == nil && a.Zone() == "" && (a.IsPrivate() || a.IsLinkLocalUnicast())
}
func validIndex(v string) bool {
	n, e := strconv.ParseUint(v, 10, 31)
	return e == nil && n > 0 && v == strconv.FormatUint(n, 10)
}
func topologyScope(links network.Links) string {
	if key := topology.NetworkKey(links); key != "" {
		return key
	}
	if prefix := topology.ActivePrefix(links); prefix.IsValid() {
		return prefix.String()
	}
	return ""
}

func (s *Server) handleFabric(r *http.Request, sub string) (any, error) {
	var q fabricRequest
	if e := parse(r, &q); e != nil {
		return nil, errors.New("交换机工作台参数无效")
	}
	q.Target = networkinput.Normalize(q.Target)
	q.Scope = networkinput.Normalize(q.Scope)
	q.Port = networkinput.Normalize(q.Port)
	ctx := r.Context()
	p, gen := s.store.Snapshot()
	id := p.Project.ID
	if id == "" {
		id = "legacy." + p.Project.Name
	}
	if q.SiteID != id {
		return nil, errors.New("现场已切换，请重新打开工作台")
	}
	f := &s.fabric
	f.mu.Lock()
	e := f.selectGeneration(gen)
	sample := f.survey
	f.mu.Unlock()
	if e != nil {
		return nil, e
	}
	switch sub {
	case "state":
		site.SortScans(p.Scans)
		saved := make([]capture, 0, len(p.Scans))
		for _, v := range p.Scans {
			saved = append(saved, info(v))
		}
		links := s.net.Links()
		graph := topology.VisibleGraph(p, links, network.ARPNeighbors(), q.History)
		prefix := topology.ActivePrefix(links)
		return map[string]any{"graph": graph, "hasScope": prefix.IsValid(), "scope": topologyScope(links), "saved": saved, "latest": info(sample)}, nil
	case "clear-graph":
		scope := topologyScope(s.net.Links())
		if scope == "" || scope != q.Scope {
			return nil, errors.New("当前网段已改变，请刷新拓扑后再清空")
		}
		e := s.store.UpdateAtGeneration(gen, func(v *site.Package) error {
			if v.Graph.ClearedAt == nil {
				v.Graph.ClearedAt = map[string]string{}
			}
			v.Graph.ClearedAt[scope] = time.Now().UTC().Format(time.RFC3339Nano)
			return nil
		})
		return map[string]bool{"ok": e == nil}, e
	case "delete-capture":
		e := s.store.UpdateAtGeneration(gen, func(v *site.Package) error {
			for i, old := range v.Scans {
				if old.ID == q.SampleID {
					v.Scans = append(v.Scans[:i], v.Scans[i+1:]...)
					return nil
				}
			}
			return errors.New("该快照已删除或不在当前现场")
		})
		if e == nil {
			f.mu.Lock()
			if f.gen == gen && f.survey.ID == q.SampleID {
				f.survey = site.Scan{}
			}
			f.mu.Unlock()
		}
		return map[string]bool{"ok": e == nil}, e
	case "save-graph":
		links, neighbors := s.net.Links(), network.ARPNeighbors()
		e := s.store.UpdateAtGeneration(gen, func(v *site.Package) error {
			v.Graph = site.Graph(topology.BuildWithNeighbors(*v, links, neighbors))
			return nil
		})
		return map[string]bool{"ok": e == nil}, e
	case "capture":
		if sample.ID == "" || sample.ID != q.SampleID {
			return nil, errors.New("请先完成一次网段扫描或设备发现，再选择这次观测")
		}
		e := s.store.UpdateAtGeneration(gen, func(v *site.Package) error {
			for _, old := range v.Scans {
				if old.ID == sample.ID {
					return nil
				}
			}
			v.Scans = append(v.Scans, sample)
			site.SortScans(v.Scans)
			if len(v.Scans) > 50 {
				v.Scans = v.Scans[len(v.Scans)-50:]
			}
			return nil
		})
		return info(sample), e
	case "compare":
		if q.Before == q.After {
			return nil, errors.New("请选择两份不同的快照")
		}
		var a, b *site.Scan
		for i := range p.Scans {
			v := &p.Scans[i]
			switch v.ID {
			case q.Before:
				if a != nil {
					return nil, errors.New("快照标识重复")
				}
				a = v
			case q.After:
				if b != nil {
					return nil, errors.New("快照标识重复")
				}
				b = v
			}
		}
		if a == nil || b == nil {
			return nil, errors.New("所选快照不在当前现场")
		}
		changes := baseline.Compare(*a, *b)
		if q.Matrix {
			return map[string]any{"changes": changes, "before": a, "after": b}, nil
		}
		return changes, nil
	case "trace":
		return mactrace.Run(ctx, p, network.Neighbors(), q.Target, q.Peers)
	}
	if !validTarget(q.Target) || (q.Version != "1" && q.Version != "2c") {
		return nil, errors.New("请输入单个局域网管理 IP 并选择 SNMP 版本")
	}
	if sub == "audit" {
		observedNetwork := topology.NetworkKey(s.net.Links())
		rep, e := snmpaudit.Run(ctx, q.Target, q.Community, q.Version)
		if e != nil {
			return nil, e
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var endpoints []mactrace.Endpoint
		if len(p.Assets) > 0 || len(p.Scans) > 0 {
			endpoints, e = mactrace.Endpoints(ctx, mactrace.Peer{Target: q.Target, Version: q.Version, Community: q.Community})
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if e != nil {
				rep.Alerts = append(rep.Alerts, "未取得完整的转发表，已保留端口和邻居观测。")
			}
		}
		neighbors := make([]topology.Link, 0, len(rep.Neighbors))
		for _, n := range rep.Neighbors {
			neighbors = append(neighbors, topology.Link{LocalPort: n.LocalPort, RemotePort: n.RemotePort, Name: n.Name, MAC: n.MAC, IP: n.ManagementIP})
		}
		e = s.store.UpdateAtGeneration(gen, func(v *site.Package) error {
			links := s.net.Links()
			key := topology.NetworkKey(links)
			if key != observedNetwork {
				return errors.New("审计期间网络已切换，请重新读取交换机")
			}
			g := topology.Build(*v, links)
			if key != "" {
				g = topology.VisibleGraph(*v, links, nil, false)
			}
			topology.MergeLLDP(&g, q.Target, rep.System.Name, neighbors)
			topology.MergeFDB(&g, q.Target, endpoints)
			if key == "" {
				v.Graph = site.Graph(g)
				return nil
			}
			if v.Graph.Nodes == nil {
				v.Graph.Nodes = make(map[string]site.Node)
			}
			// Merge a complete current graph so every parent in it stays in the same network.
			for id, node := range g.Nodes {
				node.NetworkKey = key
				v.Graph.Nodes[id] = node
			}
			return nil
		})
		if e != nil {
			return nil, e
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if e = f.selectGeneration(gen); e != nil {
			return nil, e
		}
		now := time.Now()
		for k, t := range f.audited {
			if k.target == q.Target || !t.After(now) {
				delete(f.audited, k)
			}
		}
		for _, port := range rep.PoE.Ports {
			if len(f.audited) >= 8192 {
				break
			}
			if port.AdminEnabled != nil && *port.AdminEnabled && validIndex(port.Group) && validIndex(port.Port) {
				f.audited[powerPort{q.Target, q.Version, port.Group, port.Port}] = now.Add(5 * time.Minute)
			}
		}
		return rep, nil
	}
	if !validIndex(q.Group) || !validIndex(q.Port) {
		return nil, errors.New("请从实测 PoE 端口中选择")
	}
	k := powerPort{q.Target, q.Version, q.Group, q.Port}
	switch sub {
	case "poe-preview":
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.gen != gen || !f.audited[k].After(time.Now()) {
			return nil, errors.New("请先重新读取交换机，选择已开启供电的标准 PoE 端口")
		}
		for id, g := range f.grants {
			if g.point == k || !g.expires.After(time.Now()) {
				delete(f.grants, id)
			}
		}
		if len(f.grants) >= 64 {
			return nil, errors.New("待确认操作过多，请稍候再试")
		}
		ticket, e := fabricID()
		if e != nil {
			return nil, e
		}
		f.grants[ticket] = powerGrant{k, time.Now().Add(time.Minute)}
		return map[string]string{"ticket": ticket, "target": k.target, "group": k.group, "port": k.port}, nil
	case "poe-cycle":
		if !q.Confirmed || strings.TrimSpace(q.Community) == "" {
			return nil, errors.New("需要明确确认并提供此交换机的写团体名")
		}
		f.mu.Lock()
		grant, ok := f.grants[q.Ticket]
		valid := ok && f.gen == gen && grant.point == k && grant.expires.After(time.Now()) && f.audited[k].After(time.Now())
		if valid {
			delete(f.grants, q.Ticket)
			delete(f.audited, k)
		}
		f.mu.Unlock()
		if !valid {
			return nil, errors.New("确认已失效或端口不符，请重新读取")
		}
		e := snmpaudit.Cycle(ctx, k.target, q.Community, k.group, k.port, k.version)
		return map[string]bool{"restored": e == nil}, e
	}
	return nil, errors.New("未知交换机操作")
}

func inventoryDiscoverySource(d network.Device) string {
	if strings.EqualFold(strings.TrimSpace(d.Activation), "false") && strings.Contains(strings.ToUpper(d.Method), "SADP") {
		return d.Method + " / 未激活设备"
	}
	return d.Method
}
