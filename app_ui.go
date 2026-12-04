package main

import (
	"fmt"
	"netpulse/internal/session"
	"strconv"
	"strings"
	"time"
)

// UIActivity composes existing session states; controls use the existing stop bindings.
func (a *App) UIActivity() []session.Activity {
	rows := []session.Activity{}
	if a.manager != nil {
		rows = a.manager.Activity()
	}
	if d := a.drop.View(); d.Active {
		count := 0
		for _, v := range d.Items {
			if v.Direction == "in" && v.Status == "pending" {
				count++
			}
		}
		rows = append(rows, session.Activity{ID: "drop", Kind: "drop", StartedAt: d.StartedAt, Target: strings.Join(d.Addresses, ", "), Progress: fmt.Sprintf("待接收 %d 项", count)})
	}
	if v := a.PowerTaskStatus(); v.Active {
		rows = append(rows, session.Activity{Kind: "power", ID: "power", Target: v.IP, StartedAt: v.Started})
	}
	a.fieldJobs.mu.Lock()
	for key, job := range a.fieldJobs.jobs {
		if key == "capture" {
			rows = append(rows, session.Activity{ID: key, Kind: "capture", StartedAt: job.startedAt, Target: job.target, Progress: a.captureProgress()})
		}
		if strings.HasPrefix(key, "camera-stream-") {
			rows = append(rows, session.Activity{ID: key, Kind: "video", StartedAt: job.startedAt, Target: job.target})
		}
	}
	a.fieldJobs.mu.Unlock()
	a.bench.mu.Lock()
	if m := a.bench.manager; m != nil {
		id := strconv.FormatUint(uint64(a.bench.id), 10)
		if s := m.ProbeStatus(); s.Running {
			rows = append(rows, session.Activity{ID: id, Kind: "bench", StartedAt: s.StartedAt, Target: s.Target, Progress: fmt.Sprintf("%d/%d", s.Samples, s.Total)})
		}
		if s := m.SinkStatus(); s.Running {
			rows = append(rows, session.Activity{ID: id, Kind: "sink", StartedAt: s.StartedAt, Target: fmt.Sprintf("%s:%d", s.Listen, s.BasePort)})
		}
	}
	a.bench.mu.Unlock()
	if at, active := a.overnight.Activity(); active {
		rows = append(rows, session.Activity{ID: "overnight", Kind: "overnight", Target: "分段异常时间轴", StartedAt: at})
	}
	if v := a.WatchDiagStatus(); v.Running {
		kind := "watchdiag"
		if v.Mode == "segment" {
			kind = "watchdiag-segment"
		}
		rows = append(rows, session.Activity{ID: kind, Kind: kind, Target: v.Stage, StartedAt: v.StartedAt})
	}
	if active := a.lanBench.Activity(); active.Listener != nil || active.Client.Running {
		if v := active.Listener; v != nil {
			rows = append(rows, session.Activity{ID: "lanbench-rx", Kind: "lanbench-rx", StartedAt: v.StartedAt, Target: fmt.Sprintf("监听中 :%d", v.Port)})
		}
		if v := active.Client; v.Running {
			rows = append(rows, session.Activity{ID: "lanbench", Kind: "lanbench", StartedAt: v.StartedAt, Target: v.Target, Progress: fmt.Sprintf("%.0f Mbps", v.Progress.Mbps)})
		}
	}
	if active := a.routeLoad.View(nil, ""); active.Client.Running || active.Listener != nil {
		if active.Client.Running {
			rows = append(rows, session.Activity{ID: "routeload", Kind: "routeload", StartedAt: active.Client.StartedAt})
		}
		if listener := active.Listener; listener != nil {
			rows = append(rows, session.Activity{ID: "routeload-rx", Kind: "routeload-rx", StartedAt: listener.StartedAt, Target: listener.Address})
		}
	}
	if v := a.L3InventoryStatus(); v.Running {
		started, _ := time.Parse(time.RFC3339Nano, v.Started)
		rows = append(rows, session.Activity{ID: "l3", Kind: "l3", StartedAt: started.UnixMilli(), Target: fmt.Sprintf("%d/%d 个地址", v.Done, v.Total)})
	}
	a.ghost.mu.Lock()
	if a.ghost.running {
		rows = append(rows, session.Activity{ID: "ghostloss", Kind: "ghostloss", StartedAt: a.ghost.startedAt, Target: strings.Join(a.ghost.report.Config.Targets, ", "), Progress: fmt.Sprintf("%d 次", len(a.ghost.report.Frames))})
	}
	a.ghost.mu.Unlock()
	a.scanMu.Lock()
	if a.scanCancel != nil {
		rows = append(rows, a.scanActivity)
	}
	if a.discoveryCancel != nil {
		rows = append(rows, a.discoveryActivity)
	}
	a.scanMu.Unlock()
	if a.monitor != nil {
		if v := a.monitor.View(time.Now().Unix() + 1); v.Running {
			rows = append(rows, session.Activity{ID: "monitor", Kind: "monitor", StartedAt: v.StartedAt, Target: v.Workspace.Name, Progress: fmt.Sprintf("%d 个目标", len(v.Workspace.Targets))})
		}
	}
	if a.agent != nil {
		v := a.agent.View()
		switch v.State {
		case "thinking", "approval", "measuring":
			rows = append(rows, session.Activity{ID: strconv.Itoa(v.TurnID), Kind: "ai", StartedAt: v.StartedAt, Target: fmt.Sprintf("第 %d 轮", v.TurnID)})
		}
	}
	return rows
}

func (a *App) captureProgress() string {
	a.console.mu.Lock()
	defer a.console.mu.Unlock()
	if a.console.started.IsZero() {
		return "抓包准备中"
	}
	return strconv.Itoa(a.console.count) + " 包"
}
