package main

import (
	"context"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net/netip"
	"netpulse/internal/ai"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"os"
	"strings"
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
func (a *App) runScan(ctx context.Context, live bool, measure func(context.Context) (scanner.Report, error)) (r scanner.Report, e error) {
	a.scanMu.Lock()
	if a.scanClosing || a.scanCancel != nil {
		a.scanMu.Unlock()
		return r, errors.New("已有扫描在运行或应用正在关闭")
	}
	ctx, cancel := context.WithCancel(ctx)
	a.scanCancel = cancel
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
		e = a.store.MergeNames(ctx, &r)
	}
	if e == nil {
		e = a.store.SaveScan(ctx, r)
		if e == nil {
			_, e = a.graphUpdate(ctx, r, discovery.Result{}, false)
		}
	}
	return
}
func (a *App) checkOne(ctx context.Context, c scanner.Endpoint) (scanner.Report, error) {
	return a.runScan(ctx, false, func(ctx context.Context) (scanner.Report, error) { return (scanner.ConnectEngine{}).Check(ctx, c) })
}
func (a *App) scanBatch(ctx context.Context, c scanner.BatchConfig) (scanner.Report, error) {
	return scanner.RunBatchWithHistory(ctx, c, func(p scanner.Progress) { a.scanMu.Lock(); a.scanStatus.Progress = p; a.scanMu.Unlock() }, a.store.KnownOnline)
}
func (a *App) live(ctx context.Context, c scanner.BatchConfig) (scanner.Report, error) {
	return a.runScan(ctx, true, func(ctx context.Context) (scanner.Report, error) {
		return a.scanBatch(ctx, c)
	})
}
func (a *App) RunLiveScan(c scanner.BatchConfig) (string, error) {
	r, e := a.runScan(a.ctx, true, func(ctx context.Context) (scanner.Report, error) {
		r, e := a.scanBatch(ctx, c)
		if e != nil {
			return r, e
		}
		ads, _ := discovery.Adapters()
		var cameras []discovery.Device
		for _, ad := range ads {
			matches := false
			for _, s := range ad.Prefixes {
				p, e := netip.ParsePrefix(s)
				if e != nil || p.Addr().IsLoopback() {
					continue
				}
				for _, h := range r.Hosts {
					ip, e := netip.ParseAddr(h.Address)
					if e == nil && p.Contains(ip) {
						matches = true
						break
					}
				}
				if matches {
					break
				}
			}
			if matches {
				rows, _ := discovery.ScanCameras(ctx, ad.Index)
				cameras = append(cameras, rows...)
			}
			if ctx.Err() != nil {
				return r, ctx.Err()
			}
		}
		mergeLiveCameras(&r, cameras)
		return r, nil
	})
	return r.ID, e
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
			// Multiple adapters may observe the same subnet. Bind writes only if
			// every matching row identifies the same physical device.
			mac := matches[0].MAC
			for _, d := range matches {
				if mac == "" || !strings.EqualFold(mac, d.MAC) {
					h.CameraConflict = true
					h.Camera = nil
					h.Discovery = "同一 IP 的发现身份存在冲突，请核对网卡与 MAC"
					break
				}
			}
			if h.CameraConflict {
				continue
			}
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
			h.Kind = "摄像头 / 录像机"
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
