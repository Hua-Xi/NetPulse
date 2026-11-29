package main

import (
	"context"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"net/netip"
	"netpulse/internal/blamesplit"
	"netpulse/internal/capture"
	"netpulse/internal/morse"
	"netpulse/internal/ping"
	"netpulse/internal/playbook"
	"netpulse/internal/projectio"
	"netpulse/internal/remote"
	"netpulse/internal/selfcheck"
	"netpulse/internal/sitechecks"
	"os"
	"sync"
)

type mobileView struct {
	guard   sync.Mutex
	mu      sync.Mutex
	s       *remote.Server
	closing bool
	lastID  string
	data    remote.Snapshot
	target  string
	frame   remote.Frame
}

func (a *App) phoneSnapshot() remote.Snapshot {
	a.phone.mu.Lock()
	v := a.phone.data
	v.Ping = append([]float64{}, v.Ping...)
	id := a.phone.lastID
	a.phone.mu.Unlock()
	if id != "" && a.manager != nil {
		if r, e := a.manager.Get(id); e == nil && (r.State == "running" || len(v.Ping) == 0) {
			v.Ping = nil
			for _, s := range r.Samples[max(0, len(r.Samples)-48):] {
				ms := s.RTTMs
				if s.Status != "success" {
					ms = -1
				}
				v.Ping = append(v.Ping, ms)
			}
		}
	}
	return v
}
func (a *App) RemoteState() remote.Status {
	a.phone.guard.Lock()
	defer a.phone.guard.Unlock()
	if a.phone.s != nil {
		return a.phone.s.Status()
	}
	return remote.Status{}
}
func (a *App) StopRemote() { a.phone.guard.Lock(); defer a.phone.guard.Unlock(); a.stopPhone() }
func (a *App) stopPhone() {
	a.phone.mu.Lock()
	a.phone.target = ""
	a.phone.frame = remote.Frame{}
	a.phone.mu.Unlock()
	if a.phone.s != nil {
		a.phone.s.Close()
		a.phone.s = nil
	}
}
func (a *App) StartRemote(ip, target string, index int) (remote.Status, error) {
	a.phone.guard.Lock()
	defer a.phone.guard.Unlock()
	if a.phone.closing || a.phone.s != nil {
		return remote.Status{}, errors.New("遥控已开启或窗口正在关闭")
	}
	addr, e := netip.ParseAddr(target)
	if e != nil || !addr.Is4() || !addr.IsPrivate() {
		return remote.Status{}, errors.New("请选择一个局域网设备 IP")
	}
	s, e := remote.Start(a.ctx, ip, a.phoneSnapshot, func(ctx context.Context, action string) error {
		switch action {
		case "ping", "cable":
			s := ping.Probe(ctx, ping.Config{Target: target, Source: ip, Protocol: "icmp", TimeoutMS: 800, TTL: 64, Size: 32}, 1)
			ms := s.RTTMs
			label := fmt.Sprintf("在线 %.2f ms", ms)
			if s.Status != "success" {
				ms = -1
				label = "无响应"
			}
			a.phone.mu.Lock()
			if action == "ping" {
				a.phone.data.Ping = append(a.phone.data.Ping, ms)
				if len(a.phone.data.Ping) > 48 {
					a.phone.data.Ping = append([]float64{}, a.phone.data.Ping[1:]...)
				}
			} else {
				a.phone.data.Cable = label
			}
			a.phone.mu.Unlock()
		case "blame":
			r, e := blamesplit.Run(ctx, target)
			if e != nil {
				return e
			}
			a.phone.mu.Lock()
			a.phone.data.Blame = r.Conclusion
			a.phone.mu.Unlock()
		case "capture":
			r, e := capture.Run(ctx, capture.Config{Interface: index, Filter: "all", IP: target, Seconds: 3})
			if e != nil {
				return e
			}
			a.rememberCapture(r)
		}
		return nil
	}, func() remote.Frame { a.phone.mu.Lock(); defer a.phone.mu.Unlock(); return a.phone.frame })
	if e != nil {
		return remote.Status{}, e
	}
	a.phone.mu.Lock()
	a.phone.target = target
	a.phone.frame = remote.Frame{}
	a.phone.mu.Unlock()
	a.phone.s = s
	return s.Status(), nil
}
func (a *App) rememberCapture(r capture.Report) {
	a.phone.mu.Lock()
	defer a.phone.mu.Unlock()
	n := 0
	for _, v := range r.Issues {
		n += v
	}
	a.phone.data.Capture = fmt.Sprintf("收到 %d 包，发现 %d 处异常。%s", len(r.Packets), n, r.Reason)
}
func (a *App) RunMorse(index int, ip string, seconds int) (morse.Result, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "morse")
	if e != nil {
		return morse.Result{}, e
	}
	defer end()
	return morse.Run(ctx, index, ip, seconds)
}
func (a *App) SaveSelfcheck() (string, error) {
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存远端自检脚本", DefaultFilename: "NetPulse-10s-Check.ps1", Filters: []runtime.FileFilter{{DisplayName: "PowerShell 脚本", Pattern: "*.ps1"}}})
	if e != nil || p == "" {
		return "", e
	}
	return p, projectio.Write(p, selfcheck.Script)
}
func (a *App) ImportSelfcheck() (*selfcheck.Report, error) {
	p, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择远端自检 JSON", Filters: []runtime.FileFilter{{DisplayName: "自检报告", Pattern: "*.json"}}})
	if e != nil || p == "" {
		return nil, e
	}
	f, e := os.Open(p)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, selfcheck.Limit+1))
	if e != nil {
		return nil, e
	}
	r, e := selfcheck.Parse(b)
	return &r, e
}
func (a *App) ListPlaybooks() ([]playbook.Book, error) { return playbook.List(a.ctx, a.store) }
func (a *App) SavePlaybook(b playbook.Book) error      { return playbook.Save(a.ctx, a.store, b) }
func (a *App) RunPlaybook(b playbook.Book, target string, index int) (playbook.Report, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "playbook")
	if e != nil {
		return playbook.Report{}, e
	}
	defer end()
	return sitechecks.Execute(ctx, a.store, b, target, index, func(r playbook.Row) { runtime.EventsEmit(a.ctx, "playbook:step", r) })
}

func (a *App) RecipeRecording() playbook.Recording         { return a.recipe.View() }
func (a *App) RecordRecipe(active bool) playbook.Recording { return a.recipe.Set(active) }
