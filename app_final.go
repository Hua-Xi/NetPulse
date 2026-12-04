package main

import (
	"context"
	"errors"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/blackbox"
	"netpulse/internal/fieldserv"
	"netpulse/internal/netcard"
	"netpulse/internal/tray"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

type onsite struct {
	mu       sync.Mutex
	last     map[string]fieldserv.State
	services map[string]*fieldserv.Service
	closed   bool
	tray     *tray.Handle
	quit     atomic.Bool
	commands chan int
	stop     chan struct{}
	wg       sync.WaitGroup
}

func (a *App) startOnsite() {
	a.site.last = map[string]fieldserv.State{}
	a.site.services = map[string]*fieldserv.Service{}
	a.site.commands = make(chan int, 8)
	a.site.stop = make(chan struct{})
	a.site.wg.Add(1)
	go func() {
		defer a.site.wg.Done()
		for {
			select {
			case <-a.site.stop:
				return
			case id := <-a.site.commands:
				switch id {
				case 1:
					runtime.WindowUnminimise(a.ctx)
					runtime.WindowShow(a.ctx)
				case 2:
					if a.box != nil {
						s, e := a.box.Status()
						if e == nil {
							if s.Mode == "running" {
								_ = a.box.Stop(true)
							} else if len(s.Config.Targets) > 0 {
								_ = a.box.Start(a.ctx, s.Config)
							} else {
								runtime.WindowShow(a.ctx)
							}
						}
					}
				case 3:
					a.forceExit()
				}
			}
		}
	}()
}
func (a *App) forceExit() { a.site.quit.Store(true); runtime.Quit(a.ctx) }
func (a *App) beforeClose(ctx context.Context) bool {
	a.site.mu.Lock()
	hide := a.site.tray != nil && !a.site.quit.Load()
	a.site.mu.Unlock()
	if !hide {
		for _, v := range a.UIActivity() {
			if v.Kind == "capture" || v.Kind == "bench" || v.Kind == "sink" || v.Kind == "lanbench" || v.Kind == "lanbench-rx" {
				decision, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "退出工作台", Message: "仍有抓包、测速或会话诊断在运行。退出会停止任务并释放连接，确定退出？", Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
				if err != nil || decision != "Yes" {
					a.site.quit.Store(false)
					return true
				}
				break
			}
		}
	}
	if hide {
		runtime.WindowHide(ctx)
	}
	return hide
}
func (a *App) TrayEnabled() bool {
	a.site.mu.Lock()
	defer a.site.mu.Unlock()
	return a.site.tray != nil
}
func (a *App) SetTrayEnabled(on bool) error {
	a.site.mu.Lock()
	defer a.site.mu.Unlock()
	if a.site.closed {
		return errors.New("应用正在退出")
	}
	if a.catalog == nil {
		return errors.New("设置数据库不可用")
	}
	if on == (a.site.tray != nil) {
		return nil
	}
	if on {
		h, e := tray.Start(func(id int) {
			select {
			case a.site.commands <- id:
			default:
			}
		})
		if e != nil {
			return e
		}
		if e = a.catalog.PutDocument(a.ctx, "settings", "tray", true); e != nil {
			h.Close()
			return e
		}
		a.site.tray = h
	} else {
		if e := a.catalog.PutDocument(a.ctx, "settings", "tray", false); e != nil {
			return e
		}
		a.site.tray.Close()
		a.site.tray = nil
	}
	return nil
}
func (a *App) restoreTray() {
	var enabled bool
	if a.catalog != nil && a.catalog.Document(a.ctx, "settings", "tray", &enabled) == nil && enabled {
		_ = a.SetTrayEnabled(true)
	}
}
func (a *App) closeOnsite() {
	a.site.mu.Lock()
	a.site.closed = true
	if a.site.tray != nil {
		a.site.tray.Close()
		a.site.tray = nil
	}
	if a.site.stop != nil {
		close(a.site.stop)
	}
	for _, s := range a.site.services {
		s.Close()
	}
	a.site.mu.Unlock()
	a.site.wg.Wait()
	if a.box != nil {
		a.box.Close()
	}
}
func (a *App) PickShareRoot() (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择允许下载的唯一共享目录"})
}
func (a *App) StartFieldService(c fieldserv.Config) (fieldserv.State, error) {
	a.site.mu.Lock()
	defer a.site.mu.Unlock()
	if a.site.closed || a.site.services[c.Kind] != nil {
		return fieldserv.State{}, errors.New("该服务正在运行或应用正在退出")
	}
	store := a.store
	s, e := fieldserv.StartWithAlerts(a.ctx, c, func(ctx context.Context, summary string) error {
		recordErr := store.LogInspection(ctx, "网关 ARP 哨兵", "", summary)
		notifyErr := netcard.Notify(ctx, summary, true, false)
		return errors.Join(recordErr, notifyErr)
	})
	if e != nil {
		return fieldserv.State{}, e
	}
	a.site.services[c.Kind] = s
	return s.State(), nil
}
func (a *App) StopFieldService(kind string) {
	a.site.mu.Lock()
	defer a.site.mu.Unlock()
	if s := a.site.services[kind]; s != nil {
		s.Close()
		v := s.State()
		v.Address = ""
		v.URL = ""
		a.site.last[kind] = v
		delete(a.site.services, kind)
	}
}
func (a *App) FieldServiceState(kind string) fieldserv.State {
	a.site.mu.Lock()
	defer a.site.mu.Unlock()
	if s := a.site.services[kind]; s != nil {
		return s.State()
	}
	if v, ok := a.site.last[kind]; ok {
		return v
	}
	return fieldserv.State{Kind: kind}
}
func (a *App) saveText(name, text string) (string, error) {
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存文本报告", DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: "文本文件", Pattern: "*.txt"}}})
	if p == "" || e != nil {
		return p, e
	}
	return p, os.WriteFile(p, []byte("\ufeff"+text), 0600)
}
func (a *App) ExportServiceLog(kind, level, keyword string) (string, error) {
	state := a.FieldServiceState(kind)
	var rows []fieldserv.Entry
	for _, r := range state.Logs {
		if (level == "" || level == r.Level) && strings.Contains(strings.ToLower(r.Text+" "+r.Peer), strings.ToLower(keyword)) {
			rows = append(rows, r)
		}
	}
	return a.saveText("NetPulse-"+kind+".txt", fieldserv.Text(rows))
}
func (a *App) BlackboxStatus() (blackbox.Status, error) {
	if a.box == nil {
		return blackbox.Status{}, errors.New("黑匣子数据库不可用")
	}
	return a.box.Status()
}
func (a *App) StartBlackbox(c blackbox.Config) error {
	if a.box == nil {
		return errors.New("黑匣子数据库不可用")
	}
	return a.box.Start(a.ctx, c)
}
func (a *App) StopBlackbox() error {
	if a.box == nil {
		return errors.New("黑匣子数据库不可用")
	}
	return a.box.Stop(false)
}
func (a *App) BlackboxEvents(hours int) ([]blackbox.Event, error) {
	if a.box == nil {
		return nil, errors.New("黑匣子数据库不可用")
	}
	return a.box.Recent(hours)
}
func (a *App) ExportBlackbox(hours int) (string, error) {
	if a.box == nil {
		return "", errors.New("黑匣子数据库不可用")
	}
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存故障时间轴", DefaultFilename: "NetPulse-黑匣子.txt", Filters: []runtime.FileFilter{{DisplayName: "文本文件", Pattern: "*.txt"}}})
	if p == "" || e != nil {
		return p, e
	}
	return p, a.box.ExportTimeline(p, hours)
}
