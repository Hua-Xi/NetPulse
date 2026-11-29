package main

import (
	"netpulse/internal/session"
	"strconv"
	"time"
)

// UIActivity composes existing session states; controls use the existing stop bindings.
func (a *App) UIActivity() []session.Activity {
	rows := []session.Activity{}
	if a.manager != nil {
		rows = a.manager.Activity()
	}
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
