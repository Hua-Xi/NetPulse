package main

import (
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
		rows = append(rows, session.Activity{ID: "drop", Kind: "drop", Target: "待确认 " + strconv.Itoa(count) + " 项"})
	}
	if v := a.PowerTaskStatus(); v.Active {
		rows = append(rows, session.Activity{Kind: "power", ID: "power", Target: v.IP})
	}
	a.fieldJobs.mu.Lock()
	for key := range a.fieldJobs.jobs {
		if key == "capture" {
			rows = append(rows, session.Activity{ID: key, Kind: "capture", Target: a.captureProgress()})
		}
		if strings.HasPrefix(key, "camera-stream-") {
			rows = append(rows, session.Activity{ID: key, Kind: "video", Target: "监控预览"})
		}
	}
	a.fieldJobs.mu.Unlock()
	a.bench.mu.Lock()
	if m := a.bench.manager; m != nil {
		id := strconv.FormatUint(uint64(a.bench.id), 10)
		if m.ProbeStatus().Running {
			rows = append(rows, session.Activity{ID: id, Kind: "bench", Target: "会话诊断"})
		}
		if m.SinkStatus().Running {
			rows = append(rows, session.Activity{ID: id, Kind: "sink", Target: "本机接收端"})
		}
	}
	a.bench.mu.Unlock()
	if v := a.L3InventoryStatus(); v.Running {
		rows = append(rows, session.Activity{ID: "l3", Kind: "l3", Target: "三层跨网段透视"})
	}
	a.ghost.mu.Lock()
	if a.ghost.running {
		rows = append(rows, session.Activity{ID: "ghostloss", Kind: "ghostloss", Target: "四点同轴丢包取证"})
	}
	a.ghost.mu.Unlock()
	a.scanMu.Lock()
	if a.scanCancel != nil {
		rows = append(rows, session.Activity{ID: "scanner", Kind: "scanner", Target: "设备与端口核验"})
	}
	if a.discoveryCancel != nil {
		rows = append(rows, session.Activity{ID: "discovery", Kind: "discovery", Target: "二层设备发现"})
	}
	a.scanMu.Unlock()
	if a.monitor != nil {
		if v := a.monitor.View(time.Now().Unix() + 1); v.Running {
			rows = append(rows, session.Activity{ID: "monitor", Kind: "monitor", Target: v.Workspace.Name})
		}
	}
	if a.agent != nil {
		v := a.agent.View()
		switch v.State {
		case "thinking", "approval", "measuring":
			rows = append(rows, session.Activity{ID: strconv.Itoa(v.TurnID), Kind: "ai", Target: "AI 诊断会话"})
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
	return strconv.Itoa(a.console.count) + " 包 · " + time.Since(a.console.started).Truncate(time.Second).String()
}
