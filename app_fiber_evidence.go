package main

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"netpulse/internal/snmpaudit"
	"netpulse/internal/switchcli"
)

// Keep the last measurements inside the current site's database. Terminal transcripts
// and SNMP credentials are never part of these records.
type CableEvidence struct {
	At     string             `json:"at"`
	Source string             `json:"source"`
	Device string             `json:"device"`
	Port   string             `json:"port"`
	Optics []snmpaudit.Sensor `json:"optics,omitempty"`
	Pairs  []switchcli.Pair   `json:"pairs,omitempty"`
}

func (a *App) cableEvidence(ctx context.Context) ([]CableEvidence, error) {
	if a.store == nil {
		return nil, errors.New("现场数据库暂未打开")
	}
	var rows []CableEvidence
	err := a.store.Document(ctx, "fiber-evidence", "recent", &rows)
	if errors.Is(err, sql.ErrNoRows) {
		return []CableEvidence{}, nil
	}
	return rows, err
}
func (a *App) FiberEvidence() ([]CableEvidence, error) {
	return a.cableEvidence(a.ctx)
}
func (a *App) rememberCable(ctx context.Context, v CableEvidence) error {
	if len(v.Pairs) == 0 && len(v.Optics) == 0 {
		return nil
	}
	a.fiberMu.Lock()
	defer a.fiberMu.Unlock()
	rows, err := a.cableEvidence(ctx)
	if err != nil {
		return err
	}
	v.At = time.Now().Format(time.RFC3339Nano)
	rows = append([]CableEvidence{v}, firstN(rows, 19)...)
	return a.store.PutDocument(ctx, "fiber-evidence", "recent", rows)
}
func (a *App) switchPeer(s *switchcli.Session) string {
	a.console.mu.Lock()
	defer a.console.mu.Unlock()
	if s != nil && s == a.console.session {
		return a.console.peer
	}
	return ""
}
