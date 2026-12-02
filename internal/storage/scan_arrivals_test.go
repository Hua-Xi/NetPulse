package storage

import (
	"context"
	"path/filepath"
	"testing"

	"netpulse/internal/discovery"
)

func TestDiscoveryArrivalsCountCompletedComparableBatches(t *testing.T) {
	ctx := context.Background()
	s, e := Open(filepath.Join(t.TempDir(), "site.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a := discovery.Device{IP: "192.0.2.64", MAC: "02:00:00:00:00:01", Serial: "A001", Protocols: []string{"SADP"}, Hits: 1}
	b := a
	b.MAC, b.Serial = "02:00:00:00:00:02", "B002"
	makeBatch := func(at, scope string, rows ...discovery.Device) discovery.Result {
		return discovery.Result{Index: 99, Rounds: 1, BatchScope: scope, At: at, Devices: rows}
	}
	save := func(at, scope string, rows ...discovery.Device) discovery.Result {
		r, e := s.SaveDiscovery(ctx, makeBatch(at, scope, rows...))
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	view := func(r discovery.Result, mark bool) discovery.ArrivalView {
		t.Helper()
		v, e := s.ScanArrivals(ctx, r.BatchID, mark)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	first := save("t1", "lan-one", a)
	if v := view(first, true); !v.Available || v.BaselineAt != "t1" {
		t.Fatal(v)
	}
	fresh := save("t2", "lan-one", a, b)
	k := discovery.DeviceIdentity(b).Key()
	if v := view(fresh, false); v.Labels[k] != "刚接入" {
		t.Fatal(v)
	}
	dead, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = s.SaveDiscovery(dead, makeBatch("t3", "lan-one", a, b)); e == nil {
		t.Fatal("canceled batch was recorded")
	}
	if got, _ := s.DiscoveryFor(ctx, 99); got.BatchID != fresh.BatchID {
		t.Fatalf("lost previous scan %v", got)
	}
	other := save("t4", "lan-two", a, b)
	if v := view(other, false); !v.Available || v.BaselineAt != "" || len(v.Labels) != 0 {
		t.Fatal(v)
	}
	next := save("t5", "lan-one", a, b)
	if v := view(next, false); v.Labels[k] != "持续可见" {
		t.Fatal(v)
	}
	silent := save("t6", "lan-one", a)
	if len(silent.Devices) != 2 || len(silent.CurrentDevices) != 1 || len(view(silent, false).Labels) != 0 {
		t.Fatal(silent)
	}
	b.MAC = "02-00-00-00-00-02"
	a.IP = "192.0.2.80"
	returned := save("t7", "lan-one", a, b)
	if v := view(returned, false); v.Labels[k] != "刚接入" || v.Labels[discovery.DeviceIdentity(a).Key()] != "地址变化" {
		t.Fatal(v)
	}
	if _, e = s.ScanArrivals(ctx, first.BatchID, true); e == nil {
		t.Fatal("stale baseline accepted")
	}
	empty := save("t8", "lan-one")
	if got, _ := s.DiscoveryFor(ctx, 99); got.BatchID != empty.BatchID || len(got.CurrentDevices) != 0 || len(got.Devices) == 0 {
		t.Fatal(got)
	}
}
