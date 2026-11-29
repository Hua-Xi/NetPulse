package storage

import (
	"context"
	"netpulse/internal/discovery"
	"path/filepath"
	"testing"
)

func TestDiscoveryRoundCommitAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	r := discovery.Result{Index: 9911, At: "2026-01-01T00:00:00Z", Rounds: 1, Devices: []discovery.Device{{IP: "10.1.1.2", MAC: "00:01:02:03:04:05", Hits: 1}}}
	if _, e = s.SaveDiscovery(ctx, r); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SaveDiscovery(ctx, r); e == nil {
		t.Fatal("duplicate round double count")
	}
	r.Devices = nil
	r.At = "2026-01-01T00:01:00Z"
	v, e := s.SaveDiscovery(ctx, r)
	if e != nil || len(v.Devices) != 1 || v.Devices[0].Hits != 1 || v.Rounds != 2 {
		t.Fatal(v, e)
	}
	s2, e := OpenReadOnly(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s2.Close()
	v, e = s2.DiscoveryFor(ctx, 9911)
	if e != nil || v.Rounds != 2 {
		t.Fatal(v, e)
	}
	ls, e := s2.RecentScans(ctx, 8)
	if e != nil || len(ls) != 2 || ls[0].Hosts != 0 {
		t.Fatal(ls, e)
	}
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.SaveDiscovery(ctx, r); e == nil {
		t.Fatal("cancelled write")
	}
}
