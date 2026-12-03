package session

import (
	"fmt"
	"sort"
	"time"
)

// Activity contains only the display fields needed by the desktop status bar.
type Activity struct {
	StartedAt int64  `json:"startedAt"`
	Progress  string `json:"progress,omitempty"`
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Target    string `json:"target"`
}

func (m *Manager) Activity() []Activity {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := []Activity{}
	for _, t := range m.tasks {
		if t.data.State == "running" {
			started, _ := time.Parse(time.RFC3339Nano, t.data.StartedAt)
			row := Activity{ID: t.data.ID, Kind: t.data.Kind, Target: t.data.Target, StartedAt: started.UnixMilli()}
			if t.data.Kind == "ping" {
				row.Progress = fmt.Sprintf("已探测 %d 次", t.data.Stats.Sent)
			}
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
