package netcard

import (
	"context"
	"errors"
	"netpulse/internal/ping"
	"testing"
)

func TestScopedAliasCleansOnlyItsAddressAfterCancel(t *testing.T) {
	s, m := setup(t)
	m.inv.Adapters[0].Wired = true
	s.arp = func(context.Context) (map[string]string, error) { return nil, nil }
	s.neighbor = func(int, string) bool { return false }
	s.probe = func(context.Context, ping.Config, int) ping.Sample { return ping.Sample{Status: "timeout"} }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fn := func(context.Context) error { cancel(); return context.Canceled }
	if e := s.WithTemporary(ctx, 7, "nic-1", "192.168.1.64", 24, false, fn); e == nil || len(m.calls) != 0 {
		t.Fatal("unconfirmed")
	}
	if e := s.WithTemporary(ctx, 7, "nic-1", "192.168.1.64", 24, true, fn); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if len(m.calls) != 2 || m.calls[0].Mode != "alias" || m.calls[1].Mode != "removeAlias" || m.calls[0].Profile.Addresses[0] != m.calls[1].Profile.Addresses[0] {
		t.Fatal(m.calls)
	}
	if backups, e := s.Backups(context.Background()); e != nil || len(backups) != 1 {
		t.Fatal(backups, e)
	}
}
