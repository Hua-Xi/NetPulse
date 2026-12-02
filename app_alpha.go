package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/monitor"
	"netpulse/internal/netcard"
)

func (a *App) ImportMonitor(text string) ([]monitor.Target, error) { return monitor.Parse(text) }
func (a *App) WorkspaceNames() ([]string, error)                   { return a.store.DocumentNames(a.ctx, "workspace") }
func (a *App) SaveWorkspace(w monitor.Workspace) error {
	w, err := w.Normalize()
	if err != nil {
		return err
	}
	return a.store.PutDocument(a.ctx, "workspace", w.Name, w)
}
func (a *App) LoadWorkspace(name string) (monitor.Workspace, error) {
	var w monitor.Workspace
	err := a.store.Document(a.ctx, "workspace", name, &w)
	return w, err
}
func (a *App) MonitorPreset(kind, ip, dns string, port int) (monitor.Workspace, error) {
	switch kind {
	case "office", "dnsweb":
		inv, err := a.netcard.Inspect(a.ctx)
		if err != nil {
			return monitor.Workspace{}, err
		}
		if kind == "dnsweb" {
			return monitor.DNSWeb(inv)
		}
		return monitor.Office(inv, ip, dns)
	case "camera":
		return monitor.Camera(ip, port)
	default:
		return monitor.Workspace{}, errors.New("未知专查预设")
	}
}
func (a *App) StartMonitor(w monitor.Workspace) error { return a.monitor.Start(w) }
func (a *App) StopMonitor()                           { a.monitor.Stop() }
func (a *App) MonitorView(since int64) monitor.View   { return a.monitor.View(since) }
func (a *App) MonitorPrivacy(enabled bool)            { a.monitor.Privacy(enabled) }
func (a *App) MonitorMark(note string) (monitor.Bookmark, error) {
	return a.monitor.Mark(strings.TrimSpace(note))
}
func (a *App) MonitorCompare(at int64, minutes int) []monitor.Comparison {
	return a.monitor.Comparison(at, minutes)
}
func (a *App) ExportMonitorPNG(target int) (string, error) {
	v := a.monitor.View(0)
	if len(v.Frames) == 0 || target < 0 || target >= len(v.Workspace.Targets) {
		return "", errors.New("暂无波形可导出")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存波形 PNG", DefaultFilename: "NetPulse-waveform.png", Filters: []runtime.FileFilter{{DisplayName: "PNG", Pattern: "*.png"}}})
	if err != nil || path == "" {
		return "", err
	}
	// Stage the image before replacing the file confirmed in the native save dialog.
	tmp, err := os.MkdirTemp(filepath.Dir(path), ".netpulse-png-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	staged := filepath.Join(tmp, "wave.png")
	if err = monitor.WritePNG(staged, v.Frames, target, v.Frames[len(v.Frames)-1].Time, v.Marks); err != nil {
		return "", err
	}
	return path, os.Rename(staged, path)
}
func (a *App) NetcardInventory() (netcard.Inventory, error) {
	return a.netcard.Inventory169(a.ctx, a.catalog)
}
func (a *App) NetcardProfiles() ([]netcard.Profile, error) { return a.netcard.Profiles(a.ctx) }
func (a *App) NetcardSaveProfile(p netcard.Profile) error  { return a.netcard.SaveProfile(a.ctx, p) }
func (a *App) NetcardBackups() ([]netcard.Backup, error)   { return a.netcard.Backups(a.ctx) }
func (a *App) NetcardChange(c netcard.Change, confirmed bool) (netcard.Backup, error) {
	b, err := a.netcard.Change(a.ctx, c, confirmed)
	if confirmed {
		err = a.auditAction(a.ctx, "nic", err)
	}
	return b, err
}
func (a *App) SetSentinel(enabled bool) error       { return a.sentinel.Set(enabled) }
func (a *App) SentinelStatus() netcard.SentinelView { return a.sentinel.View() }
func (a *App) TestNotification(sound bool) error {
	return netcard.Notify(a.ctx, "NetPulse 本地告警测试", true, sound)
}

func (a *App) MonitorGatewayExample() (string, error) {
	inv, err := a.netcard.Inspect(a.ctx)
	if err != nil {
		return "", err
	}
	gw, _, err := monitor.DefaultGateway(inv)
	return gw, err
}

// StartupPage accepts a fixed page name for the administrator relaunch.
func (a *App) StartupPage() string {
	for _, arg := range os.Args[1:] {
		if arg == "--page=netcard" {
			return "netcard"
		}
	}
	return "home"
}

func (a *App) NetcardGuardStatus() netcard.GuardStatus    { return a.netcard.GuardStatus() }
func (a *App) ConfirmNetworkNormal(backupID string) error { return a.netcard.ConfirmNetwork(backupID) }

func (a *App) RestartAsAdmin() error {
	return a.restartAsAdmin(launchElevated, func() { a.forceExit() })
}

// Only request shutdown after Windows has accepted the administrator launch.
func (a *App) restartAsAdmin(launch func() error, quit func()) error {
	a.elevationMu.Lock()
	defer a.elevationMu.Unlock()
	if a.elevating {
		return errors.New("正在等待管理员实例启动")
	}
	if err := launch(); err != nil {
		return err
	}
	a.elevating = true
	quit()
	return nil
}
