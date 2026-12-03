package network

import (
	"context"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestScanWithKnownReviewsMissingAndNeighborDevices(t *testing.T) {
	var mu sync.Mutex
	attempts := map[string][]time.Time{}
	probe := func(_ context.Context, addr net.IPAddr, port int, timing probeTiming) ProbeResult {
		ip := addr.String()
		if timing.tcp == quickProbeTiming.tcp {
			return ProbeResult{Online: ip == "192.0.2.1", Method: "ICMP"}
		}
		if port != 0 || timing.icmp != 650*time.Millisecond || timing.systemPing != 750*time.Millisecond ||
			timing.tcp != 550*time.Millisecond || !reflect.DeepEqual(timing.ports, []int{80, 443, 554, 8000, 22, 23}) {
			t.Errorf("unexpected review settings: %+v, port %d", timing, port)
		}
		mu.Lock()
		defer mu.Unlock()
		attempts[ip] = append(attempts[ip], time.Now())
		return ProbeResult{Online: ip == "192.0.2.2" && len(attempts[ip]) == 2 || ip == "192.0.2.4", Method: "TCP/8000"}
	}
	neighbors := func() map[string]string {
		return map[string]string{"192.0.2.4": "02:00:00:00:00:04", "192.0.2.5": "02:00:00:00:00:05"}
	}
	r, err := scanWithKnown(context.Background(), "192.0.2.0/29", Interface{},
		[]string{"192.0.2.1", "192.0.2.2", "192.0.2.3", "192.0.2.3", "192.0.2.7", "192.0.3.1"}, probe, neighbors)
	if err != nil || len(r.Devices) != 6 || len(r.Warnings) != 0 {
		t.Fatalf("unexpected report: %+v, %v", r, err)
	}
	for i, want := range []string{"online", "online", "flapping", "online", "neighbor", "unknown"} {
		if got := r.Devices[i]; got.State != want {
			t.Errorf("%s got state %q, want %q", got.IP, got.State, want)
		}
	}
	if r.Devices[1].Method != "TCP/8000（复核）" || r.Devices[3].Method != "TCP/8000（复核）" ||
		r.Devices[3].MAC != "02:00:00:00:00:04" || r.Devices[4].Method != "邻居表缓存" {
		t.Fatal("review lost the probe method or recorded ARP evidence", r.Devices)
	}
	for ip, want := range map[string]int{"192.0.2.2": 2, "192.0.2.3": 2, "192.0.2.4": 1, "192.0.2.5": 2} {
		got := attempts[ip]
		if len(got) != want {
			t.Errorf("%s received %d review attempts, want %d", ip, len(got), want)
		} else if want == 2 && got[1].Sub(got[0]) < reviewInterval {
			t.Errorf("%s retried early: %v", ip, got[1].Sub(got[0]))
		}
	}
	if len(attempts) != 4 {
		t.Fatal("review touched an unrelated target", attempts)
	}
}

func TestIncompleteReviewDoesNotReportFlapping(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	slowCalls := 0
	r, err := scanWithKnown(ctx, "192.0.2.2/32", Interface{}, []string{"192.0.2.2"},
		func(_ context.Context, _ net.IPAddr, _ int, timing probeTiming) ProbeResult {
			if timing.tcp == reviewProbeTiming.tcp {
				slowCalls++
				cancel()
			}
			return ProbeResult{Method: "TCP"}
		}, func() map[string]string { return nil })
	if err != nil || len(r.Devices) != 1 || r.Devices[0].State != "unknown" || slowCalls != 1 ||
		!strings.Contains(strings.Join(r.Warnings, " "), "1 台设备未完成复核") {
		t.Fatalf("unexpected cancelled review: %+v, calls=%d, err=%v", r, slowCalls, err)
	}
}
