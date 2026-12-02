package mactrace

import (
	"context"
	"fmt"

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

func TestTaggedTrunkExcludedAndNonresponseIsUnknown(t *testing.T) {
	tabs := table("core", "Gi0/25", false, "")
	tabs[egress] = map[string]string{"0.10": "04", "0.20": "04"}
	tabs[untagged] = map[string]string{"0.10": "04", "0.20": "00"}
	obs := analyze("10.1.1.1", wanted, tabs)
	report := link(Report{MAC: wanted}, []observation{obs})
	if len(report.Hops) != 1 || !report.Hops[0].Uplink || strings.Contains(report.Conclusion, "落点") {
		t.Fatal(report)
	}
	none := link(Report{}, []observation{{ip: "10.1.1.1", err: true}})
	if !strings.Contains(none.Conclusion, "均未成功") {
		t.Fatal(none)
	}
}

func TestSingleVLANTimeMarksAndLldpPhone(t *testing.T) {
	tab := table("access", "Ethernet1", false, "phone")
	tab[egress] = map[string]string{"2.10": "04", "5.10": "04"}
	tab[untagged] = map[string]string{"2.10": "00", "5.10": "00"}
	tab[capabilities] = map[string]string{"2345.77.5": "04"} // telephone
	hit := analyze("10.0.0.1", wanted, tab).hits[0]
	if hit.Uplink {
		t.Fatal("phone/duplicate VLAN rows classified as trunk")
	}
	tab[capabilities]["2345.77.5"] = "28" // bridge/router
	if !analyze("10.0.0.1", wanted, tab).hits[0].Uplink {
		t.Fatal("bridging neighbor classified as terminal")
	}
	delete(tab, capabilities)
	rep := link(Report{}, []observation{analyze("10.0.0.1", wanted, tab), {ip: "10.0.0.2", name: "phone"}})
	if len(rep.Hops) != 1 || !rep.Hops[0].Uplink {
		t.Fatal("known managed peer treated as terminal", rep)
	}
}
func TestFDBEndpointsExcludeAmbiguity(t *testing.T) {
	tabs := table("access", "Ethernet1", false, "")
	got := endpoints("10.0.0.1", tabs)
	if len(got) != 1 || got[0] != (Endpoint{"Ethernet1", wanted}) {
		t.Fatal(got)
	}
	tabs[vlan]["109.2.0.0.0.0.34"] = "7"
	if got := endpoints("10.0.0.1", tabs); len(got) != 0 {
		t.Fatal("roaming MAC appears under multiple ports", got)
	}
	if got := endpoints("10.0.0.1", table("access", "Ethernet1", true, "")); len(got) != 0 {
		t.Fatal("shared port published as direct", got)
	}
	tabs = table("access", "Ethernet1", false, "")
	tabs[lag] = map[string]string{"10006": "301"}
	if got := endpoints("10.0.0.1", tabs); len(got) != 0 {
		t.Fatal("aggregate member accepted", got)
	}
}
