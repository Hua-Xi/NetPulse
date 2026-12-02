package scanner

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestReviewOnlyKnownOrNeighborTargets(t *testing.T) {
	run := batchRun{ctx: context.Background(), p: plan{cfg: BatchConfig{Concurrency: 32, TimeoutMS: 500}, discovery: []int{443}}}
	known := map[string]bool{"outside": true}
	var hosts []Host
	for i := 0; i < 20; i++ {
		ip := fmt.Sprintf("192.0.2.%d", i+1)
		h := Host{Address: ip, State: "unknown"}
		switch i {
		case 0:
			h.State = "up"
		case 1, 2:
			h.State = "neighbor"
		case 3:
		default:
			known[ip] = true
		}
		hosts = append(hosts, h)
		run.p.targets = append(run.p.targets, targetHost{ip: ip})
	}
	slow := run.slowReview()
	if slow.p.cfg.TimeoutMS <= run.p.cfg.TimeoutMS || slow.p.cfg.Concurrency != 8 || run.p.cfg.Concurrency != 32 || len(slow.p.discovery) != 1 {
		t.Fatal(slow.p)
	}
	hits := map[string][]time.Time{}
	var mu sync.Mutex
	active, peak := 0, 0
	probe := func(h targetHost) string {
		mu.Lock()
		active++
		peak = max(peak, active)
		hits[h.ip] = append(hits[h.ip], time.Now())
		attempt := len(hits[h.ip])
		mu.Unlock()
		time.Sleep(time.Millisecond)
		mu.Lock()
		active--
		mu.Unlock()
		if h.ip == hosts[1].Address && attempt == 2 || h.ip == hosts[4].Address {
			return "ICMP 应答"
		}
		return ""
	}
	completed, online := 0, 0
	slow.reviewMissing(hosts, known, probe, func(done, total, delta int) {
		completed = done
		online += delta
		if total != 18 {
			t.Error(total)
		}
	})
	for i, h := range hosts {
		state, attempts := "flapping", 2
		switch i {
		case 0:
			state, attempts = "up", 0
		case 1:
			state = "up"
		case 2:
			state = "neighbor"
		case 3:
			state, attempts = "unknown", 0
		case 4:
			state, attempts = "up", 1
		}
		calls := hits[h.Address]
		if h.State != state || len(calls) != attempts {
			t.Fatalf("host %d: %+v calls %v", i, h, calls)
		}
		if len(calls) == 2 && calls[1].Sub(calls[0]) < reviewInterval {
			t.Fatal("retry spacing", calls)
		}
	}
	if len(hits["outside"]) != 0 || peak > 8 || completed != 18 || online != 2 {
		t.Fatal(hits, peak, completed, online)
	}
}
func TestCancelDuringReviewDoesNotReportFlapping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	hosts := []Host{{Address: "192.0.2.9", State: "unknown"}}
	run := batchRun{ctx: ctx, p: plan{cfg: BatchConfig{Concurrency: 1}, targets: []targetHost{{ip: hosts[0].Address}}}}
	calls := 0
	run.reviewMissing(hosts, map[string]bool{hosts[0].Address: true}, func(targetHost) string { calls++; cancel(); return "" }, func(int, int, int) {})
	if calls != 1 || hosts[0].State != "unknown" {
		t.Fatal(hosts, calls)
	}
}
