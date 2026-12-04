package main

import (
	"context"
	"errors"
	"fmt"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/inventory"
	"netpulse/internal/session"
	"time"

	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"strings"
)

type FieldOptions struct {
	Nmap     bool                `json:"nmap"`
	Npcap    bool                `json:"npcap"`
	Adapters []discovery.Adapter `json:"adapters"`
}

func (a *App) FieldOptions() (FieldOptions, error) {
	ads, e := discovery.Adapters()
	_, ne := envcheck.NmapPath()
	return FieldOptions{ne == nil, discovery.PassiveAvailable(), ads}, e
}
func (a *App) RunNativeScan(c scanner.BatchConfig, o scanner.NativeOptions) (string, error) {
	r, e := a.runScan(a.ctx, true, c.Targets, func(ctx context.Context) (scanner.Report, error) {
		a.scanMu.Lock()
		a.scanStatus.Progress.Stage = "本机 Nmap 正在测量"
		a.scanMu.Unlock()
		return scanner.Native(ctx, c, o)
	})
	return r.ID, e
}
func (a *App) Discover(c discovery.Config) (discovery.Result, error) {
	a.recipe.Note("discover")
	return a.discover(a.ctx, c)
}
func (a *App) discover(parent context.Context, c discovery.Config) (discovery.Result, error) {
	a.scanMu.Lock()
	if a.scanClosing || a.discoveryCancel != nil {
		a.scanMu.Unlock()
		return discovery.Result{}, errors.New("发现任务正在运行或软件正在退出")
	}
	ctx, cancel := context.WithCancel(parent)
	a.discoveryCancel = cancel
	a.discoveryActivity = session.Activity{ID: "discovery", Kind: "discovery", Target: fmt.Sprintf("网卡 %d", c.Index), StartedAt: time.Now().UnixMilli()}
	a.scanWG.Add(1)
	a.scanMu.Unlock()
	defer func() { cancel(); a.scanMu.Lock(); a.discoveryCancel = nil; a.scanMu.Unlock(); a.scanWG.Done() }()
	adapters, err := discovery.Adapters()
	if err != nil {
		return discovery.Result{}, err
	}
	scope := discovery.BatchScope(c, adapters)
	r, err := discovery.Run(ctx, c)
	if err != nil {
		return discovery.Result{}, err
	}
	adapters, err = discovery.Adapters()
	if err != nil || scope == "" || scope != discovery.BatchScope(c, adapters) {
		return discovery.Result{}, errors.New("发现期间网卡或网段发生变化，保留上次完整结果")
	}
	if len(r.Warnings) > 0 && !(len(r.Warnings) == 1 && strings.HasPrefix(r.Warnings[0], "所选网卡没有 IPv4 地址")) {
		return discovery.Result{}, fmt.Errorf("本批发现未完成，已保留上次结果：%s", strings.Join(r.Warnings, "；"))
	}
	r.BatchScope = scope
	if _, err = a.graphUpdate(ctx, scanner.Report{}, r, false); err != nil {
		return discovery.Result{}, err
	}
	total, err := a.store.SaveDiscovery(ctx, r)
	if err != nil {
		return discovery.Result{}, err
	}
	a.scanMu.Lock()
	a.lastDiscovery = total
	a.scanMu.Unlock()
	return total, nil
}
func (a *App) ScanArrivalView(id string, mark bool) (discovery.ArrivalView, error) {
	return a.store.ScanArrivals(a.ctx, id, mark)
}
func (a *App) DiscoveryFor(index int) (discovery.Result, error) {
	return a.store.DiscoveryFor(a.ctx, index)
}
func (a *App) DiscoveryLast() discovery.Result {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	return a.lastDiscovery
}
func (a *App) StopDiscovery() {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
}
func (a *App) SelectDiscoveryNIC(index int) error {
	ads, e := discovery.Adapters()
	if e != nil {
		return e
	}
	for _, v := range ads {
		if index == v.Index {
			a.scanMu.Lock()
			a.discoveryIndex = index
			a.scanMu.Unlock()
			return nil
		}
	}
	return errors.New("请选择有效网卡")
}
func (a *App) ArchiveDiscovery(at string) (int, error) {
	r := a.DiscoveryLast()
	return a.archiveDiscovery(r, at)
}
func (a *App) ArchiveDiscoveryFor(index int, at string) (int, error) {
	r, e := a.DiscoveryFor(index)
	if e != nil {
		return 0, e
	}
	return a.archiveDiscovery(r, at)
}
func (a *App) archiveDiscovery(r discovery.Result, at string) (int, error) {
	if at == "" || r.At != at {
		return 0, errors.New("发现批次已变化，请刷新")
	}
	var hosts []scanner.Host
	for _, d := range r.Devices {
		hosts = append(hosts, scanner.Host{Address: d.IP, MAC: d.MAC, Name: d.Model, Model: d.Model, Serial: d.Serial, Discovery: strings.TrimSpace(strings.Join(d.Protocols, " / ") + " " + d.Mask + " " + d.Port + " " + strings.Join(d.URLs, " ")), Vendor: d.Vendor, Kind: d.Kind, State: "up"})
	}
	return a.store.Archive(a.ctx, hosts, r.At)
}
func (a *App) ArchiveScan(id string) (int, error) {
	r, e := a.store.Scan(a.ctx, id)
	if e != nil {
		return 0, e
	}
	at := r.ObservedAt
	if at == "" {
		at = r.Time
	}
	return a.store.Archive(a.ctx, r.Hosts, at)
}
func (a *App) InventoryList() ([]inventory.Asset, error) { return a.store.Assets(a.ctx) }
func (a *App) InventoryEdit(v inventory.Edit) error      { return a.store.EditAsset(a.ctx, v) }
func (a *App) InventoryDelete(key string) error          { return a.store.DeleteAsset(a.ctx, key) }
func (a *App) InventoryDiff(before, after string) (inventory.Diff, error) {
	return a.store.Compare(a.ctx, before, after)
}
func (a *App) InspectionLogs() ([]storage.InspectionLog, error) { return a.store.InspectionLogs(a.ctx) }
func (a *App) InspectionPlans() ([]inventory.Plan, error) {
	ns, e := a.store.DocumentNames(a.ctx, "inspection_plan")
	if e != nil {
		return nil, e
	}
	out := []inventory.Plan{}
	for _, n := range ns {
		var p inventory.Plan
		if e = a.store.Document(a.ctx, "inspection_plan", n, &p); e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, nil
}
func (a *App) SaveInspection(p inventory.Plan) error {
	if _, e := p.Config(); e != nil {
		return e
	}
	a.planMu.Lock()
	defer a.planMu.Unlock()
	if e := a.store.PutDocument(a.ctx, "inspection_plan", p.Name, p); e != nil {
		return e
	}
	a.inspector.Set(p)
	return nil
}
func (a *App) DeleteInspection(name string) error {
	a.planMu.Lock()
	defer a.planMu.Unlock()
	if e := a.store.DeleteDocument(a.ctx, "inspection_plan", name); e != nil {
		return e
	}
	a.inspector.Set(inventory.Plan{Name: name})
	return nil
}
func (a *App) inspectOnce(ctx context.Context, p inventory.Plan) {
	c, e := p.Config()
	if e != nil {
		return
	}
	r, e := a.live(ctx, c)
	if ctx.Err() != nil {
		return
	}
	if e != nil {
		_ = a.store.LogInspection(ctx, p.Name, "", e.Error())
		return
	}
	d, e := a.store.Compare(ctx, "", r.ID)
	if e != nil {
		_ = a.store.LogInspection(ctx, p.Name, r.ID, e.Error())
		return
	}
	var alarms []string
	for _, v := range d.Changes {
		if v.Alert {
			alarms = append(alarms, v.Kind+" "+v.IP)
		}
	}
	msg := fmt.Sprintf("%d 项变更，%d 项告警", len(d.Changes), len(alarms))
	if len(alarms) > 0 {
		msg += " · " + strings.Join(alarms[:min(3, len(alarms))], "、")
	}
	_ = a.store.LogInspection(ctx, p.Name, r.ID, msg)
	if len(alarms) > 0 {
		if err := a.inspectionNotify(ctx, "巡检 "+p.Name+"："+msg, true, false); err != nil {
			_ = a.store.LogInspection(ctx, p.Name, r.ID, "系统通知未送达："+err.Error())
		}
	}
}
