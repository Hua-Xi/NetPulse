package storage

import (
	"context"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"path/filepath"
	"testing"
	"time"
)

func TestInventoryPersistenceAndBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inventory.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	h := scanner.Host{Address: "10.2.3.4", State: "up", Services: []scanner.Service{{Protocol: "tcp", Port: 80, State: "open"}}}
	at := time.Now().UTC()
	r := scanner.Report{ID: "r1", Scope: "workshop", Source: "go", Time: at.Format(time.RFC3339Nano), Hosts: []scanner.Host{h}}
	if e = s.SaveScan(ctx, r); e != nil {
		t.Fatal(e)
	}
	if d, err := s.Compare(ctx, "trusted", "r1"); err != nil || d.Before != "" || len(d.Changes) != 0 {
		t.Fatal("empty inventory must not look like a verified baseline", d, err)
	}
	if n, e := s.Archive(ctx, r.Hosts, r.Time); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if e = s.EditAsset(ctx, inventory.Edit{Key: "ip/10.2.3.4", Name: "3号光口", Area: "车间", Tags: "摄像头", Trusted: true}); e != nil {
		t.Fatal(e)
	}
	h.MAC = "00:01:02:03:04:05"
	h.Services = append(h.Services, scanner.Service{Protocol: "tcp", Port: 23, State: "open"})
	r.Hosts = []scanner.Host{h}
	r.ID = "r2"
	r.Time = at.Add(time.Second).Format(time.RFC3339Nano)
	if e = s.SaveScan(ctx, r); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Archive(ctx, r.Hosts, r.Time); e != nil {
		t.Fatal(e)
	}
	for _, before := range []string{"", "trusted", "r1"} {
		d, e := s.Compare(ctx, before, "r2")
		if e != nil || len(d.Changes) != 1 || !d.Changes[0].Alert {
			t.Fatal(before, d, e)
		}
	}
	if e = s.LogInspection(ctx, "车间", "r2", "一项告警"); e != nil {
		t.Fatal(e)
	}
	s.Close()
	ro, e := OpenReadOnly(path)
	if e != nil {
		t.Fatal(e)
	}
	aa, e := ro.Assets(ctx)
	if e != nil || len(aa) != 1 || aa[0].Key != "mac/00:01:02:03:04:05" || aa[0].Name != "3号光口" || !aa[0].Trusted || len(aa[0].Baseline.Services) != 1 {
		t.Fatal(aa, e)
	}
	if e = ro.DeleteAsset(ctx, aa[0].Key); e == nil {
		t.Fatal("read-only db accepted change")
	}
	ro.Close()
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.DeleteAsset(ctx, aa[0].Key); e != nil {
		t.Fatal(e)
	}
	aa, e = s.Assets(ctx)
	if e != nil || len(aa) != 0 {
		t.Fatal(e)
	}
	l, e := s.InspectionLogs(ctx)
	if e != nil || len(l) != 1 || l[0].Report != "r2" {
		t.Fatal(l, e)
	}
}

func TestL3InventorySaveKeepsNeighborEvidenceAndRollsBackDuplicate(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "l3.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	r := scanner.Report{ID: "l3", Time: time.Now().UTC().Format(time.RFC3339Nano), Source: "三层跨网段透视", Hosts: []scanner.Host{{Address: "10.0.0.1", State: "neighbor", Discovery: "L3-SNMP", MAC: "02:00:00:00:00:01"}}}
	if err = s.SaveInventoryScan(ctx, r); err != nil {
		t.Fatal(err)
	}
	r.Hosts = []scanner.Host{{Address: "10.0.0.2", State: "up", Discovery: "L3-TCP"}}
	if err = s.SaveInventoryScan(ctx, r); err == nil {
		t.Fatal("duplicate report succeeded")
	}
	a, err := s.Assets(ctx)
	if err != nil || len(a) != 1 || a[0].Last.State != "neighbor" || a[0].Last.Discovery != "L3-SNMP" {
		t.Fatal(a, err)
	}
}
