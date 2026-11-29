package session

import "sort"

// Activity contains only the display fields needed by the desktop status bar.
type Activity struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

func (m *Manager) Activity() []Activity {
	m.mu.Lock()
	defer m.mu.Unlock()
	rows := []Activity{}
	for _, t := range m.tasks {
		if t.data.State == "running" {
			rows = append(rows, Activity{t.data.ID, t.data.Kind, t.data.Target})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
