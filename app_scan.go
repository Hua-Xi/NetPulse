package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net/netip"
	"netpulse/internal/ai"
	"netpulse/internal/discovery"
	"netpulse/internal/l3inventory"
	"netpulse/internal/scanner"
	"netpulse/internal/session"
	"netpulse/internal/storage"
	"os"
	"sort"
	"strings"
	"time"
)

type LiveStatus struct {
	Progress scanner.Progress `json:"progress"`
	Running  bool             `json:"running"`
	ID       string           `json:"id"`
	Error    string           `json:"error"`
}

func (a *App) LiveScanStatus() LiveStatus {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	return a.scanStatus
}
func (a *App) runScan(ctx context.Context, live bool, target string, measure func(context.Context) (scanner.Report, error)) (r scanner.Report, e error) {
	a.scanMu.Lock()
	if a.scanClosing || a.scanCancel != nil {
		a.scanMu.Unlock()
		return r, errors.New("已有扫描在运行或应用正在关闭")
	}
	ctx, cancel := context.WithCancel(ctx)
	a.scanCancel = cancel
	a.scanActivity = session.Activity{ID: "scanner", Kind: "scanner", Target: target, StartedAt: time.Now().UnixMilli()}
	a.scanWG.Add(1)
	if live {
		a.scanStatus = LiveStatus{Running: true, Progress: scanner.Progress{Stage: "准备扫描"}}
	}
	a.scanMu.Unlock()
	defer func() {
		cancel()
		a.scanMu.Lock()
		a.scanCancel = nil
		if live {
			a.scanStatus.Running = false
			if e != nil {
				a.scanStatus.Error = e.Error()
			} else {
				a.scanStatus.ID = r.ID
			}
		}
		a.scanMu.Unlock()
		a.scanWG.Done()
	}()
	r, e = measure(ctx)
	if e == nil {
		fillScanIdentity(ctx, &r)
	}
	if e == nil {
		e = a.store.MergeNames(ctx, &r)
	}
	if e == nil {
		_, e = a.graphUpdate(ctx, r, discovery.Result{}, false)
		if e == nil {
			e = a.store.SaveScan(ctx, r)
		}
	}
	return
}
func (a *App) checkOne(ctx context.Context, c scanner.Endpoint) (scanner.Report, error) {
	return a.runScan(ctx, false, c.Target, func(ctx context.Context) (scanner.Report, error) { return (scanner.ConnectEngine{}).Check(ctx, c) })
}
func (a *App) scanBatch(ctx context.Context, c scanner.BatchConfig) (scanner.Report, error) {
	return scanner.RunBatchWithHistory(ctx, c, func(p scanner.Progress) { a.scanMu.Lock(); a.scanStatus.Progress = p; a.scanMu.Unlock() }, a.store.KnownOnline)
}
func (a *App) live(ctx context.Context, c scanner.BatchConfig) (scanner.Report, error) {
	return a.runScan(ctx, true, c.Targets, func(ctx context.Context) (scanner.Report, error) {
		return a.scanBatch(ctx, c)
	})
}
func (a *App) RunLiveScan(c scanner.BatchConfig) (string, error) {
	r, e := a.runScan(a.ctx, true, c.Targets, func(ctx context.Context) (scanner.Report, error) {
		before, _ := discovery.Adapters()
		r, e := a.scanBatch(ctx, c)
		if e != nil {
			return r, e
		}
		ads, _ := discovery.Adapters()
		ifaces := scanInterfaces(r.Hosts, ads)
		initial := scanInterfaces(r.Hosts, before)
		var cameras []discovery.Device
		complete := len(ifaces) == 1 && len(initial) == 1 && containsAllTargets(ifaces[0], r.Hosts) && discovery.AdapterScope(initial[0]) == discovery.AdapterScope(ifaces[0])
		for _, ad := range ifaces {
			rows, err := discovery.ScanCameras(ctx, ad.Index)
			if err != nil {
				complete = false
			}
			cameras = append(cameras, rows...)
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
		}
		mergeLiveCameras(&r, cameras)
		if complete {
			end, _ := discovery.Adapters()
			if after := scanInterfaces(r.Hosts, end); len(after) == 1 && discovery.AdapterScope(after[0]) == discovery.AdapterScope(ifaces[0]) {
				r.ArrivalScope = fmt.Sprintf("go-%x", sha256.Sum256([]byte(r.Scope+"/"+discovery.AdapterScope(ifaces[0]))))
				for _, h := range r.Hosts {
					if h.CameraConflict {
						for _, d := range h.CameraIdentities {
							r.ArrivalRows = append(r.ArrivalRows, discovery.DeviceIdentity(d))
						}
					} else if h.State == "up" {
						id := discovery.Device{IP: h.Address, MAC: h.MAC}
						if h.Camera != nil {
							id.Serial = h.Camera.Serial
							id.ConflictingSerials = h.Camera.ConflictingSerials
						}
						r.ArrivalRows = append(r.ArrivalRows, discovery.DeviceIdentity(id))
					}
				}
			}
		}
		return r, nil
	})
	return r.ID, e
}
func containsAllTargets(ad discovery.Adapter, hosts []scanner.Host) bool {
	var prefixes []netip.Prefix
	for _, raw := range ad.Prefixes {
		if p, e := netip.ParsePrefix(raw); e == nil {
			prefixes = append(prefixes, p)
		}
	}
	for _, h := range hosts {
		ip, e := netip.ParseAddr(h.Address)
		if e != nil {
			return false
		}
		matched := false
		for _, p := range prefixes {
			if p.Contains(ip) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return len(hosts) > 0
}
func scanInterfaces(hosts []scanner.Host, adapters []discovery.Adapter) []discovery.Adapter {
	var out []discovery.Adapter
	for _, ad := range adapters {
		matches := false
		for _, raw := range ad.Prefixes {
			p, e := netip.ParsePrefix(raw)
			if e != nil || p.Addr().IsLoopback() {
				continue
			}
			for _, h := range hosts {
				if ip, e := netip.ParseAddr(h.Address); e == nil && p.Contains(ip) {
					matches = true
					break
				}
			}
			if matches {
				break
			}
		}
		if matches {
			out = append(out, ad)
		}
	}
	return out
}
func mergeLiveCameras(r *scanner.Report, rows []discovery.Device) {
	byIP := map[string][]discovery.Device{}
	for _, d := range rows {
		byIP[d.IP] = append(byIP[d.IP], d)
	}
	for i := range r.Hosts {
		h := &r.Hosts[i]
		matches := byIP[h.Address]
		if len(matches) > 1 {
			// Deduplicate repeat advertisements before judging identity.
			matches = discovery.Merge(discovery.Result{}, discovery.Result{Devices: matches}).Devices
		}
		conflict := len(matches) > 1
		if len(matches) == 1 {
			d := matches[0]
			hostMAC := discovery.DeviceIdentity(discovery.Device{MAC: h.MAC}).MAC
			cameraMAC := discovery.DeviceIdentity(d).MAC
			conflict = len(d.ConflictingSerials) > 0 || hostMAC != "" && cameraMAC != "" && hostMAC != cameraMAC
		}
		if conflict {
			h.CameraConflict = true
			h.Camera = nil
			h.Discovery = "同一 IP 的发现身份存在冲突，请核对网卡与 MAC"
			for _, d := range matches {
				id := discovery.DeviceIdentity(d)
				if id.MAC != "" || id.Serial != "" {
					h.CameraIdentities = append(h.CameraIdentities, d)
				}
			}
			sort.Slice(h.CameraIdentities, func(i, j int) bool {
				return discovery.DeviceIdentity(h.CameraIdentities[i]).Key() < discovery.DeviceIdentity(h.CameraIdentities[j]).Key()
			})
			continue
		}
		for _, d := range matches {
			if h.MAC != "" && d.MAC != "" && !strings.EqualFold(h.MAC, d.MAC) || (h.MAC == "" || d.MAC == "") && len(matches) != 1 {
				continue
			}
			current := d
			h.Camera = &current
			if d.MAC != "" {
				h.MAC = d.MAC
			}
			if d.Vendor != "" {
				h.Vendor = d.Vendor
			}
			if h.State != "up" || h.Discovery == "" {
				h.Discovery = strings.Join(d.Protocols, " / ") + " 设备发现应答"
			}
			h.State = "up"
			if d.Kind != "" {
				h.Kind = d.Kind
			}
			h.Model, h.Serial = d.Model, d.Serial
			if d.Model != "" {
				h.Name = d.Model
			}
			break
		}
	}
}
func (a *App) SetBatchPermit(c scanner.BatchConfig) (scanner.BatchConfig, error) {
	pinned, e := scanner.AISelection(a.ctx, c)
	if e != nil {
		return pinned, e
	}
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	a.batchPermit = &pinned
	a.scanPermit = nil
	return pinned, nil
}
func (a *App) checkBatchPermit(ctx context.Context, targets, ports string) (ai.Result, error) {
	a.scanMu.Lock()
	p := a.batchPermit
	if p == nil || p.Targets != targets || p.Ports != ports {
		a.scanMu.Unlock()
		return ai.Result{}, errors.New("请求与资产页选定的主机和端口不一致")
	}
	a.batchPermit = nil
	a.scanMu.Unlock()
	r, e := a.live(ctx, *p)
	return ai.Result{Data: r, Page: "scanner", SessionID: r.ID}, e
}
func (a *App) CheckService(c scanner.Endpoint) (scanner.Report, error) { return a.checkOne(a.ctx, c) }
func (a *App) SetServicePermit(c scanner.Endpoint) error {
	c, e := c.Normalize()
	if e != nil {
		return e
	}
	if c.Protocol != "tcp" {
		return errors.New("AI 复核使用 TCP 连接")
	}
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	a.scanPermit = &c
	a.batchPermit = nil
	return nil
}
func (a *App) checkScanPermit(ctx context.Context, target string, port int) (ai.Result, error) {
	a.scanMu.Lock()
	p := a.scanPermit
	if p == nil || p.Target != target || p.Port != port {
		a.scanMu.Unlock()
		return ai.Result{}, errors.New("请先在资产页选定此服务并允许本轮复核")
	}
	a.scanPermit = nil
	a.scanMu.Unlock()
	r, e := a.checkOne(ctx, *p)
	return ai.Result{Data: r, Page: "scanner", SessionID: r.ID}, e
}
func (a *App) ImportScanXML(value, preset string, f scanner.Filter) (scanner.Report, error) {
	r, e := scanner.ImportXML(a.ctx, value)
	if e == nil {
		r, e = scanner.ImportFilter(preset, f, r)
	}
	if e == nil {
		e = a.store.SaveScan(a.ctx, r)
	}
	return r, e
}
func (a *App) ScanHistoryPage(offset int) ([]storage.ScanRecord, error) {
	return a.store.ScanPage(a.ctx, 50, offset)
}
func (a *App) RecentScans() ([]storage.ScanRecord, error) { return a.store.RecentScans(a.ctx, 50) }
func (a *App) LoadScan(id string) (scanner.Report, error) { return a.store.Scan(a.ctx, id) }
func (a *App) ExportScan(id, format string) (string, error) {
	r, e := a.store.Scan(a.ctx, id)
	if e != nil {
		return "", e
	}
	b, e := scanner.Export(r, format)
	if e != nil {
		return "", e
	}
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出资产报告", DefaultFilename: "NetPulse-assets-" + r.ID + "." + format, Filters: []runtime.FileFilter{{DisplayName: "资产报告", Pattern: "*." + format}}})
	if e != nil || path == "" {
		return "", e
	}
	return path, os.WriteFile(path, b, 0600)
}

func (a *App) CancelServiceCheck() {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	if a.scanCancel != nil {
		a.scanCancel()
	}
}

func fillScanIdentity(ctx context.Context, r *scanner.Report) {
	var candidates []string
	for _, h := range r.Hosts {
		if h.State == "up" && !h.CameraConflict && (h.Model == "" || h.MAC == "") {
			candidates = append(candidates, h.Address)
		}
	}
	hints := l3inventory.IdentityHints(ctx, candidates, "")
	for i := range r.Hosts {
		h := &r.Hosts[i]
		d := hints[h.Address]
		if d.MAC != "" && h.MAC != "" && d.MAC != discovery.DeviceIdentity(discovery.Device{MAC: h.MAC}).MAC {
			d = l3inventory.Device{}
		}
		if h.MAC == "" {
			h.MAC = d.MAC
		}
		if h.Name == "" {
			h.Name = d.Name
		}
		if h.Vendor == "" {
			h.Vendor = d.Vendor
		}
		if h.Model == "" {
			h.Model = d.Model
		}
		if h.Serial == "" {
			h.Serial = d.Serial
		}
		if h.Kind == "" {
			h.Kind = d.Kind
		}
		var open []int
		for _, service := range h.Services {
			if service.State == "open" {
				open = append(open, service.Port)
			}
		}
		h.Kind = l3inventory.IdentifyKind(h.Kind, h.Vendor, h.Model, open)
	}
}
