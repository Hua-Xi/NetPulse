package netcard

import (
	"context"
	"testing"
	"time"
)

func TestOfficeRestoreAlwaysGuarded(t *testing.T) {
	s, m := setup(t)
	ctx := context.Background()
	a := &m.inv.Adapters[0]
	a.DNS = []string{"192.0.2.1"}
	if e := s.SaveOffice(ctx, a.Index, a.ID); e != nil {
		t.Fatal(e)
	}
	a.DNS = []string{"203.0.113.4"}
	clock := &testClock{at: time.Unix(100, 0)}
	s.guard.clock = clock
	c := Change{Index: a.Index, ID: a.ID, Mode: "office"}
	if _, e := s.Change(ctx, c, false); e == nil {
		t.Fatal("missing confirmation")
	}
	if _, e := s.Change(ctx, c, true); e != nil {
		t.Fatal(e)
	}
	if m.calls[0].restore.DNS[0] != "192.0.2.1" {
		t.Fatal("office DNS lost")
	}
	clock.elapse(15 * time.Second)
	if s.GuardStatus().State != "restored" || m.calls[1].restore.DNS[0] != "203.0.113.4" {
		t.Fatal("rollback failed")
	}
}
