package main

import (
	"context"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/blamesplit"
	"netpulse/internal/ipam"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"os"
	"os/exec"
	"strconv"
)

func (a *App) CurrentProject() string               { return a.siteID }
func (a *App) Projects() ([]storage.Project, error) { return a.catalog.Projects(a.ctx) }
func (a *App) CreateProject(name, note string) (storage.Project, error) {
	if a.catalog == nil {
		return storage.Project{}, errors.New("现场数据库不可用")
	}
	return a.catalog.CreateProject(a.ctx, userDataDir(), name, note, nil)
}
func (a *App) RenameProject(name, note string) error {
	if a.catalog == nil {
		return errors.New("现场数据库不可用")
	}
	return a.catalog.RenameProject(a.ctx, a.siteID, name, note)
}
func (a *App) SwitchProject(id string) error {
	a.elevationMu.Lock()
	defer a.elevationMu.Unlock()
	if a.elevating {
		return errors.New("正在切换窗口")
	}
	if _, e := a.catalog.Project(a.ctx, id); e != nil {
		return e
	}
	if id == a.siteID {
		return nil
	}
	if a.netcard.GuardStatus().State == "pending" {
		return errors.New("请先确认或还原当前网卡变更")
	}
	if e := storage.SelectProject(userDataDir(), id); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e == nil {
		p := exec.Command(exe, "--handoff-from="+strconv.Itoa(os.Getpid()))
		e = p.Start()
		if e == nil {
			_ = p.Process.Release()
		}
	}
	if e != nil {
		_ = storage.SelectProject(userDataDir(), a.siteID)
		return e
	}
	a.elevating = true
	a.forceExit()
	return nil
}
func (a *App) ExportProject() (string, error) {
	p, e := a.catalog.Project(a.ctx, a.siteID)
	if e != nil {
		return "", e
	}
	b, e := projectio.Export(a.ctx, a.store, p)
	if e != nil {
		return "", e
	}
	if e = projectio.CheckVault(a.ctx, a.catalog, b); e != nil {
		return "", e
	}
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存现场交接包", DefaultFilename: "现场交接.netpulse.json", Filters: []runtime.FileFilter{{DisplayName: "NetPulse 现场交接包", Pattern: "*.netpulse.json"}}})
	if path == "" || e != nil {
		return "", e
	}
	return path, projectio.Write(path, b)
}
func (a *App) ImportProject() (string, error) {
	path, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "导入为新现场", Filters: []runtime.FileFilter{{DisplayName: "NetPulse 现场交接包", Pattern: "*.netpulse.json"}}})
	if path == "" || e != nil {
		return "", e
	}
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	p, e := projectio.Import(a.ctx, a.catalog, userDataDir(), f)
	return p.ID, e
}
func (a *App) ReadIPAM(cidr string) (ipam.Matrix, error) { return ipam.Read(a.ctx, a.store, cidr) }
func (a *App) SaveIPAM(n ipam.Note) error                { return ipam.Save(a.ctx, a.store, n) }
func (a *App) RunBlame(target string) (blamesplit.Report, error) {
	a.blameMu.Lock()
	if a.blameCancel != nil {
		a.blameMu.Unlock()
		return blamesplit.Report{}, errors.New("已有分层诊断在运行")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.blameCancel = cancel
	a.blameMu.Unlock()
	defer func() { cancel(); a.blameMu.Lock(); a.blameCancel = nil; a.blameMu.Unlock() }()
	a.recipe.Note("blame")
	r, e := blamesplit.Run(ctx, target)
	if e == nil {
		a.phone.mu.Lock()
		a.phone.data.Blame = r.Conclusion
		a.phone.mu.Unlock()
	} else if errors.Is(e, context.Canceled) {
		e = errors.New("已停止分层诊断")
	}
	return r, e
}
func (a *App) StopBlame() {
	a.blameMu.Lock()
	defer a.blameMu.Unlock()
	if a.blameCancel != nil {
		a.blameCancel()
	}
}
func (a *App) SaveOffice(index int, id string) error { return a.netcard.SaveOffice(a.ctx, index, id) }
