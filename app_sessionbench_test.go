// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"path/filepath"
	"testing"

	"netpulse/internal/storage"
)

func TestBenchPageLifetime(t *testing.T) {
	a := NewApp()
	first, err := a.OpenSessionBench()
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.OpenSessionBench()
	if err != nil || first == second {
		t.Fatal(second, err)
	}
	a.CloseSessionBench(first)
	if _, err = a.SessionBenchStatus(second); err != nil {
		t.Fatal("stale page cancelled active page", err)
	}
	if _, err = a.SessionBenchStatus(first); err == nil {
		t.Fatal("stale page accepted")
	}
	if _, err = a.StartSessionSink(second, 0, "0.0.0.0/0", 19100, 4); err == nil {
		t.Fatal("accepted wildcard address as a NIC")
	}
	a.CloseSessionBench(second)
	if _, err = a.SessionBenchStatus(second); err == nil {
		t.Fatal("closed page accepted")
	}
	a.bench.shutdown()
	if _, err = a.OpenSessionBench(); err == nil {
		t.Fatal("opened after shutdown")
	}
}

func TestBenchBaselineUsesCurrentSiteAndScenario(t *testing.T) {
	open := func(name string) *App {
		s, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return &App{ctx: context.Background(), siteID: name, store: s}
	}
	office, lab := open("office"), open("lab")
	for _, source := range []string{"probe", "simulation", ""} {
		if _, err := office.SaveSessionBaseline("出口", source, 2000); err == nil {
			t.Fatal("non-equipment baseline", source)
		}
	}
	if _, err := office.SaveSessionBaseline(" 出口 ", "idle", 2000); err != nil {
		t.Fatal(err)
	}
	if _, err := lab.SessionCapacity("出口", "remaining", 500); err == nil {
		t.Fatal("cross-site baseline")
	}
	if _, err := office.SessionCapacity("另一个出口", "remaining", 500); err == nil {
		t.Fatal("cross-scenario baseline")
	}
	b, err := office.SessionBaseline("出口")
	if err != nil || b.Source != "idle" || b.Limit != 2000 {
		t.Fatal(b, err)
	}
	r, err := office.SessionCapacity("出口", "remaining", 500)
	if err != nil || r.Used != 1500 || r.Percent != 25 {
		t.Fatal(r, err)
	}
	names, err := office.SessionBaselineScenes()
	if err != nil || len(names) != 1 || names[0] != "出口" {
		t.Fatal(names, err)
	}
}
