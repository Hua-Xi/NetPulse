package autoheal

import (
	"context"
	"netpulse/internal/netcard"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func TestSixClassesAndCleanEvidence(t *testing.T) {
	base := Evidence{AdapterID: "guid", Index: 3, Admin: true, Gateway: "10.0.0.1"}
	cases := []struct {
		edit func(*Evidence)
		want []string
	}{
		{func(v *Evidence) { v.DHCP = true; v.Addresses = []string{"169.254.2.8"} }, []string{"renewDHCP"}},
		{func(v *Evidence) { v.StaticPrefixes = []string{"192.168.0.8/24"}; v.Office = true }, []string{"dhcp", "office"}},
		{func(v *Evidence) { v.Proxy = "127.0.0.1:7890"; v.ProxyRefused = true }, []string{"proxy"}},
		{func(v *Evidence) { v.DNSTest = "fail"; v.FallbackDNS = true }, []string{"flushDNS", "repairDNS"}},
		{func(v *Evidence) { v.MetricConflict = true }, []string{"metric"}},
		{func(v *Evidence) { v.BadNeighbor = true; v.GatewayTest = "fail" }, []string{"clearARP"}},
	}
	for _, tc := range cases {
		v := base
		tc.edit(&v)
		p := Diagnose(v).Plans
		if len(p) != len(tc.want) {
			t.Fatal(p)
		}
		for i, mode := range tc.want {
			if p[i].mode != mode {
				t.Fatal(p)
			}
		}
	}
	base.Proxy = "localhost:7890"
	base.DHCP = true
	base.Addresses = []string{"169.254.1.1", "10.0.0.10"}
	base.BadNeighbor = true
	base.GatewayTest = "ok"
	if len(Diagnose(base).Plans) > 0 {
		t.Fatal("clean link got a repair")
	}
}
func TestApprovalAndRetest(t *testing.T) {
	e := New(&netcard.Service{})
	state := Evidence{AdapterID: "guid", Index: 2, Admin: true, DNSTest: "fail", Connectivity: "ok"}
	reads, writes := 0, 0
	e.read = func(context.Context, int) (Evidence, error) { reads++; return state, nil }
	e.repair = func(ctx context.Context, index int, id, mode string, confirmed bool) (netcard.Backup, error) {
		writes++
		if !confirmed || mode != "flushDNS" || id != "guid" || index != 2 {
			t.Fatal("wrong write")
		}
		state.DNSTest = "ok"
		return netcard.Backup{}, nil
	}
	p := Diagnose(state).Plans[0]
	ctx := context.Background()
	if _, err := e.Apply(ctx, 2, p.ID, false); err == nil || reads != 0 || writes != 0 {
		t.Fatal("missing approval")
	}
	if _, err := e.Apply(ctx, 2, "outdated", true); err == nil || writes != 0 {
		t.Fatal("stale plan")
	}
	state.Admin = false
	if _, err := e.Apply(ctx, 2, p.ID, true); err == nil || writes != 0 {
		t.Fatal("missing admin")
	}
	state.Admin = true
	r, err := e.Apply(ctx, 2, p.ID, true)
	if err != nil || reads != 4 || writes != 1 || r.After.Evidence.DNSTest != "ok" || !strings.Contains(r.Summary, "失败 → 通") {
		t.Fatal(reads, writes, r, err)
	}
	if _, err := e.Apply(ctx, 2, p.ID, true); err == nil || writes != 1 {
		t.Fatal("reused solved plan")
	}
}
func TestProxyUndoAndSelection(t *testing.T) {
	for _, s := range []string{"1.2.3.4:80", "http://localhost:80", "localhost:65536"} {
		if loopbackProxy(s) {
			t.Fatal(s)
		}
	}
	db, err := storage.Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e := New(&netcard.Service{Store: db})
	on := true
	v := Evidence{AdapterID: "guid", Index: 2, Proxy: "127.0.0.1:1080", ProxyRefused: true}
	e.read = func(context.Context, int) (Evidence, error) { v.ProxyRefused = on; return v, nil }
	e.flags = func() (uint32, error) { return 6, nil }
	e.proxy = func(addr string, newValue bool, flags uint32) error {
		if flags != 6 {
			t.Fatal("original PAC and proxy flags lost")
		}
		if addr != v.Proxy || on == newValue {
			t.Fatal(addr, newValue)
		}
		on = newValue
		return nil
	}
	ctx := context.Background()
	p := Diagnose(v).Plans[0]
	outcome, err := e.Apply(ctx, 2, p.ID, true)
	if err != nil || on {
		t.Fatal(outcome, err)
	}
	if err = e.UndoProxy(ctx, outcome.BackupID, false); err == nil || on {
		t.Fatal("unconfirmed undo")
	}
	if err = e.UndoProxy(ctx, outcome.BackupID, true); err != nil || !on {
		t.Fatal(err)
	}
	if err = e.UndoProxy(ctx, outcome.BackupID, true); err == nil {
		t.Fatal("repeated undo")
	}
	inv := netcard.Inventory{Adapters: []netcard.Adapter{{Index: 2, ID: "v", Name: "VPN", Status: "Up", IPv4: true}, {Index: 3, ID: "w", Name: "LAN", Status: "Up", IPv4: true}}, Routes: []netcard.Route{{Index: 3, Destination: "0.0.0.0/0", Metric: 4, InterfaceMetric: 100}, {Index: 2, Destination: "0.0.0.0/0", Metric: 2, InterfaceMetric: 20}}}
	ev, err := selectLink(inv, 3)
	if err != nil || ev.Exit != "VPN" || !ev.MetricConflict {
		t.Fatal(ev, err)
	}
}
