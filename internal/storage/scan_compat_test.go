package storage

import (
	"context"
	"path/filepath"
	"testing"

	"netpulse/internal/scanner"
)

func TestScanHistoryReadsLegacyAndTransactionalHostRows(t *testing.T) {
	ctx := context.Background()
	s, e := Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, e = s.db.Exec("INSERT INTO scan_reports(id,observed,source,hosts,services,body) VALUES(?,?,?,?,?,?)", "old", "2025", "legacy", 1, 0, []byte(`{"id":"old","hosts":[{"address":"192.0.2.9","services":[]}]}`))
	if e != nil {
		t.Fatal(e)
	}
	old, e := s.Scan(ctx, "old")
	if e != nil || len(old.Hosts) != 1 || old.Hosts[0].Address != "192.0.2.9" {
		t.Fatal(e, old)
	}
	old.Hosts[0].Address = "127.0.0.1"
	if e = s.SaveScan(ctx, old); e == nil {
		t.Fatal("duplicate ID must roll back")
	}
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM scan_hosts WHERE report='old'").Scan(&count); e != nil || count != 0 {
		t.Fatal(e, count)
	}
	r := scanner.Report{ID: "new", Hosts: []scanner.Host{{Address: "127.0.0.1", Groups: []scanner.PortGroup{{Ports: "80-82", Count: 3, Protocol: "tcp", State: "closed"}}}}}
	if e = s.SaveScan(ctx, r); e != nil {
		t.Fatal(e)
	}
	r, e = s.Scan(ctx, "new")
	if e != nil || r.Hosts[0].Groups[0].Count != 3 {
		t.Fatal(e, r)
	}
}
