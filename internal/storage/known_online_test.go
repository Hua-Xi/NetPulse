package storage

import (
	"context"
	"netpulse/internal/scanner"
	"path/filepath"
	"testing"
)

func TestKnownOnlineSelectsObservedProjectIPsIncludingLegacyReports(t *testing.T) {
	s, e := Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	r := scanner.Report{ID: "recent", Time: "2026", Hosts: []scanner.Host{{Address: "192.0.2.1", State: "up"}, {Address: "192.0.2.2", State: "unknown"}, {Address: "192.0.2.4", State: "up"}}}
	if e = s.SaveScan(ctx, r); e != nil {
		t.Fatal(e)
	}
	_, e = s.db.Exec("INSERT INTO scan_reports(id,observed,source,hosts,services,body) VALUES(?,?,?,?,?,?)", "old", "2025", "legacy", 1, 0, []byte(`{"hosts":[{"state":"up","address":"192.0.2.3"}]}`))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Archive(ctx, []scanner.Host{{Address: "192.0.2.5", State: "up"}}, "2025"); e != nil {
		t.Fatal(e)
	}
	ips, e := s.KnownOnline(ctx, []string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.5"})
	if e != nil || len(ips) != 3 || !ips["192.0.2.1"] || !ips["192.0.2.3"] || !ips["192.0.2.5"] {
		t.Fatal(ips, e)
	}
}

func TestNewestObservationWinsAcrossOverlappingAndLegacyScans(t *testing.T) {
	st, e := Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	ctx := context.Background()
	const up = "192.0.2.1"
	const wentDown = "192.0.2.2"
	const recovered = "192.0.2.3"
	const orphan = "192.0.2.4"
	ip := []string{up, wentDown, recovered, orphan}
	// A newly imported old embedded snapshot must not outrank newer observations.
	legacy := []byte(`{"observedAt":"2026-01-01T09:00:00Z","hosts":[{"address":"192.0.2.1","state":"up"},{"address":"192.0.2.2","state":"up"},{"address":"192.0.2.3","state":"up"}]}`)
	_, e = st.db.Exec("INSERT INTO scan_reports(id,observed,source,hosts,services,body) VALUES(?,?,?,?,?,?)", "legacy", "2026-01-02T13:00:00Z", "legacy", 3, 0, legacy)
	if e != nil {
		t.Fatal(e)
	}
	if e = st.SaveScan(ctx, scanner.Report{ID: "subset", Time: "2026-01-02T10:00:00Z", Hosts: []scanner.Host{{Address: wentDown, State: "down"}, {Address: recovered, State: "unknown"}}}); e != nil {
		t.Fatal(e)
	}
	if _, e = st.Archive(ctx, []scanner.Host{{Address: wentDown, State: "up"}}, "2026-01-01T12:00:00Z"); e != nil {
		t.Fatal(e)
	}
	if _, e = st.Archive(ctx, []scanner.Host{{Address: recovered, State: "up"}}, "2026-01-02T11:00:00Z"); e != nil {
		t.Fatal(e)
	}
	if e = st.SaveScan(ctx, scanner.Report{ID: "flap", Time: "2026-01-02T12:00:00Z", Hosts: []scanner.Host{{Address: up, State: "flapping"}, {Address: wentDown, State: "flapping"}, {Address: orphan, State: "flapping"}}}); e != nil {
		t.Fatal(e)
	}
	known, e := st.KnownOnline(ctx, ip)
	if e != nil || len(known) != 2 || !known[up] || !known[recovered] {
		t.Fatal(known, e)
	}
}
