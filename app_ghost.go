package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"net/netip"
	"netpulse/internal/ghostloss"
	"netpulse/internal/netcard"
	"netpulse/internal/projectio"
	"sync"
	"time"
)

type ghostCapture struct {
	mu        sync.Mutex
	id        int
	startedAt int64
	running   bool
	report    ghostloss.Report
	note      string
}
type GhostView struct {
	ID      int               `json:"id"`
	Running bool              `json:"running"`
	Total   int               `json:"total"`
	From    int               `json:"from"`
	Config  ghostloss.Config  `json:"config"`
	Frames  []ghostloss.Frame `json:"frames"`
	Note    string            `json:"note"`
}

// Keep only next-hop addresses. Adapter descriptions and CLI output can contain site data.
func defaultNextHops(routes []netcard.Route) []string {
	seen := map[string]bool{}
	var result []string
	for _, r := range routes {
		if r.Destination != "0.0.0.0/0" && r.Destination != "::/0" {
			continue
		}
		addr, e := netip.ParseAddr(r.NextHop)
		if e != nil || addr.IsUnspecified() {
			continue
		}
		value := addr.WithZone("").String()
		if !seen[value] {
			result = append(result, value)
			seen[value] = true
		}
		if len(result) == 64 {
			break
		}
	}
	return result
}
func (a *App) StartGhost(c ghostloss.Config) (int, error) {
	c.Route = nil
	c, err := ghostloss.Normalize(c)
	if err != nil {
		return 0, err
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "ghostloss")
	if err != nil {
		return 0, err
	}
	g := &a.ghost
	g.mu.Lock()
	g.id++
	id := g.id
	g.report = ghostloss.Report{Config: c}
	g.note = ""
	g.running = true
	g.startedAt = time.Now().UnixMilli()
	g.mu.Unlock()
	go func() {
		defer end()
		routeCtx, stop := context.WithTimeout(ctx, 3*time.Second)
		inv, e := (netcard.WindowsExecutor{}).Inspect(routeCtx)
		stop()
		if e == nil {
			c.Route = defaultNextHops(inv.Routes)
		}
		g.mu.Lock()
		g.report.Config = c
		g.mu.Unlock()
		var previous string
		_, err := ghostloss.Run(ctx, c, func(f ghostloss.Frame) {
			g.mu.Lock()
			g.report.Frames = append(g.report.Frames, f)
			g.mu.Unlock()
			if f.Event != "" && f.Event != previous {
				runtime.EventsEmit(a.ctx, "field:voice", "loss")
			}
			previous = f.Event
		})
		g.mu.Lock()
		defer g.mu.Unlock()
		g.running = false
		switch {
		case errors.Is(err, context.Canceled):
			g.note = "已停止，已采的记录可导出"
		case err != nil:
			g.note = err.Error()
		default:
			g.note = "采集结束"
		}
	}()
	return id, nil
}

// A cursor also carries the run ID, so opening the monitor after a restart cannot join unrelated runs.
func (a *App) GhostFrames(id, after int) GhostView {
	g := &a.ghost
	g.mu.Lock()
	defer g.mu.Unlock()
	n := len(g.report.Frames)
	if id != g.id || after < 0 || after > n {
		after = 0
	}
	end := min(n, after+256)
	return GhostView{g.id, g.running, n, after, g.report.Config, append([]ghostloss.Frame{}, g.report.Frames[after:end]...), g.note}
}
func (a *App) ExportGhost(id int, masked bool) (string, error) {
	g := &a.ghost
	g.mu.Lock()
	if g.id != id || g.running || len(g.report.Frames) == 0 {
		g.mu.Unlock()
		return "", errors.New("请先结束采集，并确认有可导出的采样")
	}
	report := g.report
	g.mu.Unlock()
	if !masked {
		raw, err := json.Marshal(struct{ Targets, Route []string }{report.Config.Targets, report.Config.Route})
		if err != nil {
			return "", err
		}
		if a.store == nil {
			return "", errors.New("未打开现场数据库，无法校验导出内容")
		}
		if err = projectio.CheckVault(a.ctx, a.store, raw); err != nil {
			return "", err
		}
		if a.catalog != nil && a.catalog != a.store {
			if err = projectio.CheckVault(a.ctx, a.catalog, raw); err != nil {
				return "", err
			}
		}
	}
	data, err := ghostloss.HTML(report, masked)
	if err != nil {
		return "", err
	}
	return a.saveDocument("四点丢包时间胶囊", "html", data)
}
