package storage

import (
	"context"
	"netpulse/internal/scanner"
	"path/filepath"
	"testing"
)

func TestTimelinePaginationUsesTimeAcrossScopeAndImportOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	db, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := context.Background()
	// The oldest snapshot was imported last. A page boundary cannot erase its link to its successor.
	for _, r := range []scanner.Report{
		{ID: "c", Scope: "A", Time: "2026-06-03T00:00:00Z", Source: "go", Hosts: []scanner.Host{{Address: "192.0.2.10", State: "up", Services: []scanner.Service{{Protocol: "tcp", Port: 445, State: "open"}}}}},
		{ID: "b", Scope: "B", Time: "2026-06-02T00:00:00Z", Source: "go"},
		{ID: "a", Scope: "A", Time: "2026-06-01T00:00:00Z", Source: "go", Hosts: []scanner.Host{{Address: "192.0.2.10", State: "up"}}},
	} {
		if e := db.SaveScan(ctx, r); e != nil {
			t.Fatal(e)
		}
	}
	ro, e := OpenReadOnly(path)
	if e != nil {
		t.Fatal(e)
	}
	defer ro.Close()
	page, e := ro.Timeline(ctx, 1, 0)
	if e != nil || len(page) != 1 || page[0].Before != "a" || len(page[0].Changes) != 1 || page[0].Changes[0].Kind != "新观察到高危端口" {
		t.Fatal(page, e)
	}
	page, e = ro.Timeline(ctx, 1, 1)
	if e != nil || len(page) != 1 || page[0].Before != "" || page[0].ID != "b" {
		t.Fatal(page, e)
	}
	if _, e = ro.Timeline(ctx, 0, 0); e == nil {
		t.Fatal("accepted invalid page size")
	}
}
