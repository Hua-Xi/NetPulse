package netcard

import (
	"context"
	"testing"
	"time"
)

func TestHealGuardUsesThirtySecondsAndScopedRollback(t *testing.T) {
	for _, test := range []struct{ mode, undo string }{{"metric", "restoreMetrics"}, {"repairDNS", "restoreDNS"}, {"renewDHCP", "restoreIP"}, {"dhcp", "restoreIP"}} {
		t.Run(test.mode, func(t *testing.T) {
			s, m := setup(t)
			defer s.Close()
			m.inv.Adapters[0].DHCP = true
			m.inv.Adapters[0].DNSSettings = []DNSSetting{{Family: "IPv4", Manual: true, Servers: []string{"10.0.0.1"}}}
			clock := &testClock{at: time.Unix(0, 0)}
			s.guard.clock = clock
			if _, e := s.Heal(context.Background(), 7, "nic-1", test.mode, false); e == nil || len(m.calls) > 0 {
				t.Fatal("no approval")
			}
			b, e := s.Heal(context.Background(), 7, "nic-1", test.mode, true)
			if e != nil || b.ID == "" || clock.duration != 30*time.Second {
				t.Fatal(b, e, clock.duration)
			}
			clock.elapse(29 * time.Second)
			if s.GuardStatus().State != "pending" {
				t.Fatal("early rollback")
			}
			clock.elapse(time.Second)
			if s.GuardStatus().State != "restored" || len(m.calls) != 2 || m.calls[1].Mode != test.undo {
				t.Fatal(m.calls)
			}
		})
	}
}
