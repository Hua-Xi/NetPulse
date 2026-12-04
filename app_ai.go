package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"netpulse/internal/ai"
	"netpulse/internal/baseline"
	"netpulse/internal/blamesplit"
	"netpulse/internal/capture"
	"netpulse/internal/cctv"
	"netpulse/internal/diag"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/mtr"
	"netpulse/internal/mystery"
	"netpulse/internal/netcard"
	"netpulse/internal/ping"
	"netpulse/internal/printer"
	"netpulse/internal/probeops"
	"netpulse/internal/session"
	"netpulse/internal/switchcli"
	"netpulse/internal/toolbox"
	"netpulse/internal/watchdiag"
	"strconv"
	"strings"
	"time"
)

type diagnostics struct{ a *App }

func lastN[T any](v []T, n int) []T {
	if len(v) > n {
		return v[len(v)-n:]
	}
	return v
}
func firstN[T any](v []T, n int) []T {
	if len(v) > n {
		return v[:n]
	}
	return v
}
func (d diagnostics) Read(ctx context.Context, name string) (any, error) {
	a := d.a
	switch name {
	case "get_switch_context":
		s, e := a.currentSwitch()
		if e != nil {
			return nil, e
		}
		if s.Protocol != "ssh" && s.Protocol != "serial" {
			return nil, errors.New("请选择 SSH 或串口连接")
		}
		vendor, e := s.Identify(ctx)
		if e != nil {
			return nil, e
		}
		return ai.Object{"session": s.ConnectionID, "device": a.switchPeer(s), "vendor": vendor.Vendor, "model": vendor.Model}, nil
	case "get_heal_plans":
		return a.checkHeal(ctx, 0, "AI 只读检查")
	case "get_switch_tdr":
		rows, err := a.cableEvidence(ctx)
		var pairs []CableEvidence
		for _, r := range rows {
			if len(r.Pairs) > 0 {
				pairs = append(pairs, r)
			}
		}
		if err != nil {
			return nil, err
		}
		if terminal, e := a.currentSwitch(); e == nil {
			parsed := switchcli.ParseTDR(terminal.View(0).Text)
			if len(parsed) > 0 {
				pairs = append([]CableEvidence{{Source: "当前终端回显", Device: a.switchPeer(terminal), Pairs: parsed}}, pairs...)
			}
		}
		return pairs, nil
	case "compare_scan_matrix":
		a.mu.Lock()
		ids := append([]string(nil), a.matrixIDs...)
		a.mu.Unlock()
		return a.attendance(ctx, ids)
	case "get_topology_state":
		g, e := a.getGraph(ctx)
		if e != nil {
			return nil, e
		}
		return a.siteTopology(ctx, g), nil
	case "get_local_ports":
		return toolbox.LocalPorts(ctx)
	case "compare_health_baseline":
		return baseline.Verify(ctx, a.store)
	case "get_env_and_nics":
		r := envcheck.Check(a.dataDir)
		return ai.Object{"system": r.OS, "admin": r.Admin, "interfaces": r.Interfaces, "capabilities": r.Capabilities}, nil
	case "get_routes_and_metrics":
		inv, e := a.netcard.Inspect(ctx)
		if e != nil {
			return nil, e
		}
		var defaults []netcard.Route
		for _, r := range inv.Routes {
			if r.Destination == "0.0.0.0/0" || r.Destination == "::/0" {
				defaults = append(defaults, r)
			}
		}
		var metrics []ai.Object
		for _, n := range inv.Adapters {
			metrics = append(metrics, ai.Object{"index": n.Index, "name": n.Name, "metrics": n.Metrics})
		}
		return ai.Object{"defaultRoutes": defaults, "interfaces": metrics, "routes": inv.Routes, "routeCount": len(inv.Routes)}, nil
	case "get_lan_measurements":
		return watchdiag.Evidence(a.lanBench.Activity().Client, a.WatchDiagStatus()), nil
	case "get_monitor_state_and_events":
		v := a.monitor.View(time.Now().Unix() - 4)
		return ai.Object{"workspace": v.Workspace, "running": v.Running, "recentFrames": v.Frames, "events": lastN(v.Events, 16), "marks": lastN(v.Marks, 16)}, nil
	case "get_asset_inventory":
		return a.store.Assets(ctx)
	case "diff_latest_scan":
		return a.store.Compare(ctx, "trusted", "")
	case "get_recent_scans":
		return a.store.RecentScans(ctx, 12)
	case "get_recent_history":
		rows, e := a.manager.ListHistory()
		if e != nil {
			return nil, e
		}
		var out []ai.Object
		for _, r := range firstN(rows, 8) {
			row := ai.Object{"id": r.ID, "kind": r.Kind, "target": r.Target, "time": r.StartedAt, "state": r.State}
			if s, e := a.manager.Get(r.ID); e == nil {
				row["stats"] = s.Stats
				row["hops"] = len(s.Hops)
				row["mtu"] = s.MTUResult
			}
			out = append(out, row)
		}
		return out, nil
	}
	return nil, errors.New("未知数据源")
}
func sessionEvidence(s session.Session, round int) ai.Object {
	out := ai.Object{"id": s.ID, "target": s.Target, "type": s.Kind, "state": s.State, "startedAt": s.StartedAt, "stats": s.Stats}
	if s.Error != "" {
		out["error"] = s.Error
	}
	switch s.Kind {
	case "ping":
		out["samples"] = lastN(s.Samples, 6)
		out["mos"] = s.MOS
	case "mtr":
		out["round"] = s.Round
		out["hops"] = s.Hops
		out["routeChanges"] = lastN(s.RouteChanges, 8)
		for _, f := range s.Playback {
			if f.Round == round {
				out["round"] = round
				out["hops"] = f.Hops
				break
			}
		}
	case "mtu":
		out["mtu"] = s.MTUResult
	case "size":
		out["sizes"] = firstN(s.SizeResults, 20)
	case "sweep":
		out["addresses"] = firstN(s.SweepResults, 64)
		out["totalAddresses"] = len(s.SweepResults)
	}
	return out
}
func (d diagnostics) Measure(ctx context.Context, name string, args ai.Object) (ai.Result, error) {
	m := d.a.manager
	target, _ := args["target"].(string)
	var id string
	var err error
	if ctx.Err() != nil {
		return ai.Result{}, ctx.Err()
	}
	if strings.HasPrefix(name, "heal_") {
		index := int(args["interface"].(float64))
		id := args["planId"].(string)
		result, err := d.a.executeHeal(ctx, index, id, name, true)
		return ai.Result{Data: result, Page: "home"}, err
	}
	switch name {
	case "run_printer_audit":
		role, _ := args["role"].(string)
		code, _ := args["code"].(string)
		v, e := d.a.printerAudit(ctx, printer.Request{Role: role, Target: target, Code: code})
		return ai.Result{Page: "printer", Data: ai.Object{"receipt": v.Receipt, "findings": v.Findings, "ports": v.Ports, "events": v.Events}}, e
	case "run_office_mystery":
		mode, _ := args["mode"].(string)
		v, e := d.a.officeCheck(ctx, mystery.Request{Mode: mode, Target: target})
		return ai.Result{Page: "office", Data: ai.Object{"findings": v.Findings}}, e
	case "run_switch_command":
		s, e := d.a.currentSwitch()
		if e != nil {
			return ai.Result{}, e
		}
		if s.ConnectionID != args["session"] || d.a.switchPeer(s) != args["device"] {
			return ai.Result{}, errors.New("连接已变化，请重新读取设备并确认")
		}
		out, e := s.ApprovedConfig(ctx, args["vendor"].(string), args["commands"].(string))
		e = d.a.auditAction(ctx, "switch", e)
		return ai.Result{Data: out, Page: "switchcli"}, e
	case "run_switch_inspect":
		v, err := d.a.switchInspection(ctx, args["vendor"].(string), args["task"].(string))
		return ai.Result{Data: v, Page: "switchcli"}, err
	case "run_packet_capture":
		job, end, e := d.a.fieldJobs.begin(ctx, "capture")
		if e != nil {
			return ai.Result{}, e
		}
		defer end()
		v, e := capture.Run(job, capture.Config{Interface: int(args["interface"].(float64)), Seconds: 5})
		return ai.Result{Page: "capture", Data: map[string]any{"packets": len(v.Packets), "issues": v.Issues}}, e
	case "run_traffic":
		v, e := d.a.readTraffic(ctx, 2, 0)
		return ai.Result{Page: "traffic", Data: v}, e
	case "run_cctv_audit":
		v, e := d.a.auditCameras(ctx, cctv.Request{Targets: []string{target}, Seconds: 3})
		return ai.Result{Page: "cctv", Data: v}, e
	case "run_l2_radar":
		v, e := d.a.runRadar(ctx, int(args["interface"].(float64)), 5, false)
		return ai.Result{Page: "radar", Data: v}, e
	case "run_snmp_audit":
		v, e := d.a.runSNMP(ctx, target, "")
		return ai.Result{Page: "snmp", Data: v}, e
	case "run_blame":
		v, e := blamesplit.Run(ctx, target)
		return ai.Result{Data: v, Page: "blame"}, e
	case "send_wol":
		mac, _ := args["mac"].(string)
		e := toolbox.Wake(ctx, mac)
		return ai.Result{Data: "已发送唤醒报文，请核实设备是否上线", Page: "toolbox"}, e
	case "run_ping", "run_tcping", "run_http_ping", "run_udp_dns_ping":
		p := ping.Config{Target: target, Protocol: "icmp", Count: 4, IntervalMS: 250, TimeoutMS: 900}
		switch name {
		case "run_tcping":
			p.Protocol = "tcp"
		case "run_http_ping":
			p.Protocol = "http"
			p.Count = 1
		case "run_udp_dns_ping":
			p.Protocol = "dns"
			p.Count = 1
			if args["protocol"] == "udp" {
				p.Protocol = "udp"
			}
		}
		if port, ok := args["port"].(float64); ok {
			p.Port = int(port)
		}
		id, err = m.StartPing(p)
	case "run_mtr":
		id, err = m.StartMTR(mtr.Config{Target: target, Count: 1, MaxHops: 16, TimeoutMS: 600})
	case "run_mtu_probe":
		id, err = m.StartMTU(probeops.MTUConfig{Target: target, MinMTU: 576, MaxMTU: 1500, TimeoutMS: 650})
	case "run_size_sweep":
		id, err = m.StartSizeSweep(probeops.SizeConfig{Target: target, StartSize: 32, EndSize: 1400, Step: 228, Count: 2, IntervalMS: 100, TimeoutMS: 800})
	case "run_ip_sweep":
		hosts, e := probeops.ParseTargets(target)
		if e != nil || len(hosts) > 64 {
			return ai.Result{}, errors.New("每次最多 64 个地址")
		}
		id, err = m.StartSweep(probeops.SweepConfig{Targets: target, Concurrency: 4, TimeoutMS: 600})
	case "run_l2_discovery":
		d.a.scanMu.Lock()
		index := d.a.discoveryIndex
		d.a.discoveryIndex = 0
		d.a.scanMu.Unlock()
		if index == 0 {
			return ai.Result{}, errors.New("请先在工程宝发现页选定本次使用的网卡")
		}
		v, e := d.a.discover(ctx, discovery.Config{Index: index, Seconds: 3, Rounds: 1})
		return ai.Result{Page: "scanner", Data: v}, e
	case "run_port_scan":
		if ports, ok := args["ports"].(string); ok {
			return d.a.checkBatchPermit(ctx, target, ports)
		}
		port, ok := args["port"].(float64)
		if !ok {
			return ai.Result{}, errors.New("缺少端口")
		}
		return d.a.checkScanPermit(ctx, target, int(port))
	case "run_burst_ping":
		id, err = m.StartBurst(target)
	default:
		return ai.Result{}, errors.New("未注册的探测")
	}
	if err != nil {
		return ai.Result{}, err
	}
	res := ai.Result{SessionID: id}
	if err = m.Wait(ctx, id); err != nil {
		_ = m.Stop(id)
		_ = m.Wait(context.Background(), id)
		return res, err
	}
	s, err := m.Get(id)
	if err != nil {
		return res, err
	}
	res.Page = s.Kind
	data := sessionEvidence(s, 0)
	if h := hintFor(s, 0); h != "" {
		data["tunnelHint"] = h
	}
	res.Data = data
	if s.State == "failed" {
		return res, errors.New(s.Error)
	}
	return res, nil
}
func hintFor(s session.Session, round int) string {
	first := ""
	hops := s.Hops
	for _, f := range s.Playback {
		if f.Round == round {
			hops = f.Hops
			break
		}
	}
	if len(hops) > 0 && hops[0].TTL == 1 {
		first = hops[0].Address
	}
	if len(s.Samples) > 0 {
		var c ping.Config
		_ = json.Unmarshal([]byte(s.Config), &c)
		sample := s.Samples[len(s.Samples)-1]
		if c.TTL == 1 || sample.TTL == 1 {
			first = sample.Address
		}
	}
	if first == "" {
		return ""
	}
	return diag.TunnelHint(envcheck.Check("").Interfaces, first)
}
func (a *App) AITunnelHint(id string, round int) string {
	s, e := a.manager.Get(id)
	if e != nil {
		return ""
	}
	return hintFor(s, round)
}
func (a *App) AISettings() (ai.Settings, error) { return a.presets.Settings(a.ctx) }
func (a *App) AIInterfaces() ([]string, error)  { return ai.InterfaceNames() }
func (a *App) AISavePreset(p ai.Preset, key string, clear bool) error {
	return a.presets.Save(a.ctx, p, key, clear)
}
func (a *App) AISelectPreset(name string) error            { return a.presets.Select(a.ctx, name) }
func (a *App) AIDeletePreset(name string) error            { return a.presets.Delete(a.ctx, name) }
func (a *App) AITestPreset(name string) error              { return a.presets.Test(a.ctx, name) }
func (a *App) AIView() ai.View                             { return a.agent.View() }
func (a *App) AIControl(id int, action, clue string) error { return a.agent.Control(id, action, clue) }
func (a *App) AIApprove(turn, card int, allow bool) error  { return a.agent.Decide(turn, card, allow) }
func (a *App) AIStart(t ai.Turn) error {
	var gateways []string
	for _, nic := range envcheck.Check("").Interfaces {
		if nic.Up {
			gateways = append(gateways, nic.Gateways...)
		}
	}
	a.scanMu.Lock()
	if p := a.batchPermit; p != nil && !t.Automatic && !t.Handoff {
		t.Evidence += "\n资产页已选定一次批量复核范围。target=" + p.Targets + " ports=" + p.Ports
	}
	a.scanMu.Unlock()
	return a.presets.Start(a.ctx, a.agent, t, gateways)
}

// Page evidence is built from measurement data. Configuration records and keys
// are intentionally outside the diagnostic data provider.
func (a *App) AIPacket(page, id string, round int) (string, error) {
	var v any
	var e error
	provider := diagnostics{a}
	switch page {
	case "perf":
		v, e = provider.Read(a.ctx, "get_lan_measurements")
	case "discovery":
		if index, err := strconv.Atoi(id); err == nil && index > 0 {
			v, e = a.DiscoveryFor(index)
		} else {
			v = a.DiscoveryLast()
		}
	case "inventory":
		v, e = a.InventoryList()
	case "hosts":
		v, e = a.LocalHosts()
	case "mac", "cidr", "wol":
		v = ai.Object{"status": "当前页尚无计算结果"}
	case "matrix", "topology", "toolbox", "baseline":
		key := map[string]string{"matrix": "compare_scan_matrix", "topology": "get_topology_state", "toolbox": "get_local_ports", "baseline": "compare_health_baseline"}[page]
		v, e = provider.Read(a.ctx, key)
	case "scanner":
		if id == "" {
			v, e = a.store.RecentScans(a.ctx, 12)
		} else {
			v, e = a.store.Scan(a.ctx, id)
		}
	case "environment", "netcard", "monitor", "history":
		source := map[string]string{"environment": "get_env_and_nics", "netcard": "get_routes_and_metrics", "monitor": "get_monitor_state_and_events", "history": "get_recent_history"}
		v, e = provider.Read(a.ctx, source[page])
	case "ping", "mtr", "mtu", "size", "sweep":
		if id == "" {
			v = ai.Object{"status": "本页尚无实测会话"}
		} else {
			var s session.Session
			s, e = a.manager.Get(id)
			if e == nil {
				if s.Kind != page {
					return "", errors.New("所选会话与页面不匹配")
				}
				data := sessionEvidence(s, round)
				if h := hintFor(s, round); h != "" {
					data["tunnelHint"] = h
				}
				v = data
			}
		}
	default:
		return "", errors.New("未知页面")
	}
	if e != nil {
		return "", e
	}
	b, e := ai.ObservationJSON(v, 48000, true)
	if e != nil {
		return "", e
	}
	return fmt.Sprintf("# NetPulse %s 诊断包\n\n- 页面：%s\n- 采集时间：%s\n\n## 实测数据\n\n```json\n%s\n```\n", a.GetVersion(), page, time.Now().Format(time.RFC3339), string(b)), nil
}
