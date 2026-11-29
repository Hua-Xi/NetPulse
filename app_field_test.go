package main

import (
	"context"
	"netpulse/internal/ai"
	"netpulse/internal/discovery"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"testing"
	"time"
)

func TestArchiveAndInspectThroughDesktop(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	ctx := context.Background()
	a := NewApp()
	a.startup(ctx)
	defer a.shutdown(ctx)
	p := inventory.Plan{Name: "Loopback", Targets: "127.0.0.1", Preset: "hosts", Minutes: 15, Enabled: true}
	if e := a.SaveInspection(p); e != nil {
		t.Fatal(e)
	}
	plans, e := a.InspectionPlans()
	if e != nil || len(plans) != 1 {
		t.Fatal(e, plans)
	}
	// Inject a previous offline observation; the current ICMP discovery is real.
	c, _ := p.Config()
	r, e := scanner.RunBatch(ctx, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	if r.Hosts[0].State != "up" {
		t.Skip("loopback ICMP not available")
	}
	r.Hosts[0].State = "down"
	if e = a.store.SaveScan(ctx, r); e != nil {
		t.Fatal(e)
	}
	var notices int
	a.inspectionNotify = func(context.Context, string, bool, bool) error { notices++; return nil }
	a.inspectOnce(ctx, p)
	if notices != 1 {
		t.Fatal("expected one local alert", notices)
	}
	a.inspectOnce(ctx, p)
	if notices != 1 {
		t.Fatal("duplicate alert")
	}
	logs, e := a.InspectionLogs()
	if e != nil || len(logs) != 2 || logs[0].Report == "" {
		t.Fatal(e, logs)
	}
	if n, e := a.ArchiveScan(logs[0].Report); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	a.lastDiscovery = discovery.Result{At: time.Now().Format(time.RFC3339Nano), Devices: []discovery.Device{{IP: "192.0.2.40", Model: "Test switch", Protocols: []string{"LLDP"}}}}
	if _, e := a.ArchiveDiscovery("stale"); e == nil {
		t.Fatal("stale batch")
	}
	if n, e := a.ArchiveDiscovery(a.lastDiscovery.At); e != nil || n != 1 {
		t.Fatal(e, n)
	}
	if v, e := a.InventoryList(); e != nil || len(v) != 2 {
		t.Fatal(e, v)
	}
	if _, e := (diagnostics{a}).Measure(ctx, "run_l2_discovery", ai.Object{}); e == nil {
		t.Fatal("missing operator-selected NIC")
	}
	if e = a.DeleteInspection(p.Name); e != nil {
		t.Fatal(e)
	}
}
