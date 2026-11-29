package main

import (
	"context"
	"netpulse/internal/ai"
	"netpulse/internal/scanner"
	"testing"
)

func TestBatchApprovalScopeAndScannerHistory(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	a := NewApp()
	ctx := context.Background()
	a.startup(ctx)
	defer a.shutdown(ctx)
	c := scanner.BatchConfig{Targets: "127.0.0.1-2", Ports: "80,443", Preset: "camera"}
	pinned, e := a.SetBatchPermit(c)
	if e != nil {
		t.Fatal(e)
	}
	for _, args := range []ai.Object{{"target": "127.0.0.1-3", "ports": pinned.Ports}, {"target": pinned.Targets, "ports": "22"}} {
		if _, e := (diagnostics{a}).Measure(ctx, "run_port_scan", args); e == nil {
			t.Fatal("scope changed")
		}
	}
	args := ai.Object{"target": pinned.Targets, "ports": pinned.Ports}
	res, e := (diagnostics{a}).Measure(ctx, "run_port_scan", args)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = (diagnostics{a}).Measure(ctx, "run_port_scan", args); e == nil {
		t.Fatal("replayed selection")
	}
	s := a.LiveScanStatus()
	if s.Running || s.ID != res.SessionID || s.Progress.Done != 4 {
		t.Fatalf("%+v", s)
	}
	r, e := a.LoadScan(s.ID)
	if e != nil || len(r.Hosts) != 2 || len(r.Hosts[0].Services) != 2 {
		t.Fatal(r, e)
	}
	rows, e := a.RecentScans()
	if e != nil || len(rows) != 1 || rows[0].Services != 4 {
		t.Fatal(rows, e)
	}
}
