package netcard

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"netpulse/internal/ping"
	"netpulse/internal/storage"
)

type executorMock struct {
	inv     Inventory
	calls   []Change
	onApply func(Change) error
}

func (e *executorMock) Inspect(context.Context) (Inventory, error) { return e.inv, nil }
func (e *executorMock) Apply(_ context.Context, _ Adapter, c Change) error {
	e.calls = append(e.calls, c)
	if e.onApply != nil {
		return e.onApply(c)
	}
	return nil
}
func setup(t *testing.T) (*Service, *executorMock) {
	t.Helper()
	st, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m := &executorMock{inv: Inventory{Admin: true, Adapters: []Adapter{{ID: "nic-1", Index: 7, IPv4: true, Status: "Up", Addresses: []Address{{IP: "192.0.2.20", Prefix: 24}}, LiveAddresses: []string{"192.0.2.20"}, Metrics: []Metric{{Family: "IPv4", Value: 25, Automatic: true}}}}}}
	return &Service{Store: st, Exec: m}, m
}
func TestBackupBeforeMutationAndRestore(t *testing.T) {
	s, m := setup(t)
	ctx := context.Background()
	m.onApply = func(c Change) error {
		b, err := s.Backups(ctx)
		if err != nil || len(b) != len(m.calls) {
			t.Fatalf("backup not committed before apply: %+v %v", b, err)
		}
		return nil
	}
	change := Change{Index: 7, ID: "nic-1", Mode: "metric", Metric: Metric{Family: "IPv4", Value: 50}}
	if _, err := s.Change(ctx, change, false); err == nil || len(m.calls) > 0 {
		t.Fatal("unconfirmed change")
	}
	b, err := s.Change(ctx, change, true)
	if err != nil || b.Adapter.Metrics[0].Value != 25 {
		t.Fatal(b, err)
	}
	if _, err = s.Change(ctx, Change{Index: 7, ID: "nic-1", Mode: "restore", Backup: b.ID}, true); err != nil {
		t.Fatal(err)
	}
	if m.calls[1].Mode != "restoreMetrics" || !m.calls[1].restore.Metrics[0].Automatic {
		t.Fatal(m.calls[1])
	}
}
func TestAliasRollbackAndNoPrivilege(t *testing.T) {
	s, m := setup(t)
	ctx := context.Background()
	c := Change{Index: 7, ID: "nic-1", Mode: "alias", Profile: Profile{Addresses: []Address{{IP: "192.0.2.21", Prefix: 24}}}}
	m.inv.Admin = false
	if _, err := s.Change(ctx, c, true); err == nil || len(m.calls) > 0 {
		t.Fatal("non-admin change")
	}
	m.inv.Admin = true
	c.ID = "stale"
	if _, err := s.Change(ctx, c, true); err == nil || len(m.calls) > 0 {
		t.Fatal("replaced adapter")
	}
	c.ID = "nic-1"
	m.onApply = func(c Change) error {
		if c.Mode == "alias" {
			return errors.New("simulated DAD failure")
		}
		return nil
	}
	b, err := s.Change(ctx, c, true)
	if err == nil || b.ID == "" || len(m.calls) != 2 || m.calls[1].Mode != "removeAlias" {
		t.Fatal(b, err, m.calls)
	}
	s.Store = nil
	if _, err = s.Change(ctx, c, true); err == nil || len(m.calls) != 2 {
		t.Fatal("applied without backup")
	}
}
func TestProfilesAndTemporaryConflictAvoidance(t *testing.T) {
	s, m := setup(t)
	ctx := context.Background()
	for _, p := range []Profile{
		{Name: "bad", Addresses: []Address{{IP: "192.0.2.255", Prefix: 24}}},
		{Name: "bad", Addresses: []Address{{IP: "192.0.2.1", Prefix: 24}}, Gateway: "192.0.3.1"},
		{Name: "bad", DHCP: true, Addresses: []Address{{IP: "192.0.2.1", Prefix: 24}}},
	} {
		if s.SaveProfile(ctx, p) == nil {
			t.Fatal(p)
		}
	}
	if err := s.SaveProfile(ctx, Profile{Name: "办公 DHCP", DHCP: true}); err != nil {
		t.Fatal(err)
	}
	p, err := s.Profiles(ctx)
	if err != nil || len(p) != 1 || !p[0].DHCP {
		t.Fatal(p, err)
	}
	s.arp = func(context.Context) (map[string]string, error) {
		return map[string]string{"192.0.2.254": "existing-mac"}, nil
	}
	checked := []string{}
	s.neighbor = func(index int, ip string) bool {
		if index != 7 {
			t.Fatal(index)
		}
		checked = append(checked, ip)
		return ip == "192.0.2.253"
	}
	s.probe = func(_ context.Context, c ping.Config, seq int) ping.Sample {
		if c.Source != "192.0.2.20" || seq != 1 {
			t.Fatal(c, seq)
		}
		if c.Target == "192.0.2.252" {
			return ping.Sample{Status: "success"}
		}
		return ping.Sample{Status: "timeout"}
	}
	if _, err = s.Change(ctx, Change{Index: 7, ID: "nic-1", Mode: "temporary", Target: "192.0.2.1", Prefix: 24}, true); err != nil {
		t.Fatal(err)
	}
	if len(checked) != 3 || len(m.calls) != 1 || m.calls[0].Profile.Addresses[0].IP != "192.0.2.251" {
		t.Fatal(checked, m.calls)
	}
}
func TestProfileRestoreAndFailedApplyReplayIPv4Snapshot(t *testing.T) {
	s, m := setup(t)
	ctx := context.Background()
	a := &m.inv.Adapters[0]
	a.DHCP = true
	a.Gateways = []Route{{NextHop: "192.0.2.1", Metric: 77, Protocol: "NetMgmt"}}
	c := Change{Index: 7, ID: "nic-1", Mode: "profile", Profile: Profile{Addresses: []Address{{IP: "192.0.2.33", Prefix: 24}}, Gateway: "192.0.2.1"}}
	m.onApply = func(c Change) error {
		if c.Mode == "profile" {
			return errors.New("simulated gateway failure")
		}
		if c.Mode != "restoreIP" || !c.restore.DHCP || c.restore.Addresses[0].IP != "192.0.2.20" || c.restore.Gateways[0].Metric != 77 {
			t.Fatal(c)
		}
		return nil
	}
	b, err := s.Change(ctx, c, true)
	if err == nil || len(m.calls) != 2 || b.ID == "" {
		t.Fatal(b, err, m.calls)
	}
	if _, err = s.Change(ctx, Change{Index: 7, ID: "nic-1", Mode: "restore", Backup: b.ID}, true); err != nil || len(m.calls) != 3 {
		t.Fatal(m.calls, err)
	}
}
func TestLinkDebounce(t *testing.T) {
	var d EdgeDetector
	input := []bool{true, true, false, true, false, false, true, true, true, false, false, true, true}
	for i, v := range input {
		want := i == 7 || i == 12
		if got := d.Step("adapter", v); got != want {
			t.Fatalf("step %d got %v want %v", i, got, want)
		}
	}
	if d.Step("new adapter", true) {
		t.Fatal("existing link reported as fresh")
	}
}
