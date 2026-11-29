package main

import (
	"context"
	"encoding/json"
	"netpulse/internal/ghostloss"
	"netpulse/internal/netcard"
	"netpulse/internal/storage"
	"netpulse/internal/switchcli"
	"netpulse/internal/vault"
	"path/filepath"
	"strings"
	"testing"
)

func TestGhostCursorAndRouteScope(t *testing.T) {
	routes := defaultNextHops([]netcard.Route{{Destination: "192.0.2.0/24", NextHop: "192.0.2.2"}, {Destination: "0.0.0.0/0", NextHop: "192.0.2.1"}, {Destination: "0.0.0.0/0", NextHop: "192.0.2.1"}, {Destination: "::/0", NextHop: "fe80::1%3"}})
	if len(routes) != 2 || routes[0] != "192.0.2.1" || routes[1] != "fe80::1" {
		t.Fatal(routes)
	}
	a := &App{}
	a.ghost.id = 3
	a.ghost.report.Frames = make([]ghostloss.Frame, 301)
	v := a.GhostFrames(2, 290)
	if v.ID != 3 || v.From != 0 || v.Total != 301 || len(v.Frames) != 256 {
		t.Fatal("old cursor not discarded")
	}
	v = a.GhostFrames(3, len(v.Frames))
	if len(v.Frames) != 45 || v.From != 256 {
		t.Fatal("missing frames")
	}
	if _, e := a.ExportGhost(2, true); e == nil {
		t.Fatal("exported stale capture")
	}
}
func TestConfigurationAuditKeepsSealedInputLocal(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	a := &App{ctx: ctx, store: db}
	raw := []byte("hostname west\nline vty 0 4\n transport input telnet\n password 0 super-private-value\n")
	sealed, e := vault.Seal(raw)
	if e != nil {
		t.Fatal(e)
	}
	if e = retainConfig(ctx, db, "west", "cisco", sealed); e != nil {
		t.Fatal(e)
	}
	backups, e := a.ConfigBackups()
	if e != nil || len(backups) != 1 {
		t.Fatal(e)
	}
	findings, e := a.AuditSwitchConfigs([]string{backups[0].ID}, nil, nil)
	if e != nil || len(findings) < 2 {
		t.Fatal(e, findings)
	}
	body, _ := json.Marshal(findings)
	if strings.Contains(string(body), "super-private-value") {
		t.Fatal("credential in findings")
	}
	if _, e = a.AuditSwitchConfigs([]string{"other-project"}, []switchcli.ConfigInput{}, nil); e == nil {
		t.Fatal("accepted unknown snapshot")
	}
}
