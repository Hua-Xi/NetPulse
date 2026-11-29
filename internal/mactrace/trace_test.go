package mactrace

import (
	"context"
	"fmt"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const wanted = "02:00:00:00:00:22"

func table(host, iface string, branch bool, neighbor string) map[string]map[string]string {
	t := map[string]map[string]string{sysName: {"0": host}, classic: {"2.0.0.0.0.34": "6"}, vlan: {"108.2.0.0.0.0.34": "6"}, bridge: {"6": "10006"}, ifName: {"10006": iface}}
	if neighbor != "" {
		t[localID] = map[string]string{"77": iface}
		t[remote] = map[string]string{"2345.77.5": neighbor}
	}
	if branch {
		t[vlan]["110.2.0.0.0.0.40"] = "6"
	}
	return t
}
func TestChainUsesIndependentPortNamespaces(t *testing.T) {
	root, access := "192.0.2.30", "192.0.2.20"
	for _, branch := range []bool{false, true} {
		read := func(ctx context.Context, ip string) (map[string]map[string]string, error) {
			if ip == access {
				return table("west", "Gi1/0/17", branch, ""), nil
			}
			return table("core", "Gi0/24", true, "west"), nil
		}
		r, e := trace(context.Background(), Report{MAC: wanted}, []string{access, root}, read)
		if e != nil || len(r.Hops) != 2 || r.Hops[0].Switch != root || r.Hops[1].Count != map[bool]int{false: 1, true: 2}[branch] || !strings.Contains(r.Conclusion, "Gi1/0/17") || strings.Contains(r.Conclusion, "傻瓜") != branch {
			t.Fatal(r, e)
		}
	}
}
func TestUnknownAndDisjointPaths(t *testing.T) {
	for _, unknown := range []bool{true, false} {
		m := wanted
		if unknown {
			m = "02:00:00:00:00:40"
		}
		r, e := trace(context.Background(), Report{MAC: m}, []string{"192.0.2.10", "192.0.2.11"}, func(ctx context.Context, s string) (map[string]map[string]string, error) {
			return table("duplicate", "port17", false, ""), nil
		})
		if e != nil || unknown && len(r.Hops) != 0 || !unknown && (!strings.Contains(r.Conclusion, "不能串成") || len(r.Hops) != 2) {
			t.Fatal(r, e)
		}
	}
}
func TestAliasesAndCancellation(t *testing.T) {
	if mac("020000000022") != wanted || mac("ff:ff:ff:ff:ff:ff") != "" {
		t.Fatal("MAC normalization")
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	var active, maxLive atomic.Int32
	ready := make(chan struct{}, 6)
	read := func(ctx context.Context, _ string) (map[string]map[string]string, error) {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			v := maxLive.Load()
			if n <= v || maxLive.CompareAndSwap(v, n) {
				break
			}
		}
		ready <- struct{}{}
		<-ctx.Done()
		return nil, ctx.Err()
	}
	peers := []string{}
	for i := 1; i < 20; i++ {
		peers = append(peers, fmt.Sprintf("192.0.2.%d", i))
	}
	done := make(chan error, 1)
	go func() { _, e := trace(ctx, Report{MAC: wanted}, peers, read); done <- e }()
	for i := 0; i < 6; i++ {
		select {
		case <-ready:
		case <-time.After(time.Second):
			t.Fatal("workers not started")
		}
	}
	stop()
	select {
	case e := <-done:
		if e != context.Canceled || active.Load() != 0 || maxLive.Load() != 6 {
			t.Fatal(e, maxLive.Load())
		}
	case <-time.After(time.Second):
		t.Fatal("cancel stalled")
	}
}
func TestNoConfiguredSwitches(t *testing.T) {
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = Run(context.Background(), db, wanted); e == nil || !strings.Contains(e.Error(), "SNMP") {
		t.Fatal(e)
	}
}
