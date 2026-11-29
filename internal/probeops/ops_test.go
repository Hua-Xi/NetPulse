package probeops

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"netpulse/internal/ping"
)

func TestTargetBoundaries(t *testing.T) {
	for _, bad := range []string{"", "192.168.1.0/8", "10.0.0.0/8", "300.1.1.1", "host.example", "10.0.0.9-1", "::/64", "0.0.0.0", "224.0.0.1"} {
		if _, err := ParseTargets(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	for input, want := range map[string]int{"192.168.1.0/24": 254, "10.0.0.1-254": 254, "10.0.0.0/31": 2, "::1/128": 1, "127.0.0.1\n127.0.0.1,127.0.0.2": 2, "10.1.0.1-10.1.1.1": 257} {
		got, err := ParseTargets(input)
		if err != nil || len(got) != want {
			t.Fatalf("%q got %d %v, want %d", input, len(got), err, want)
		}
	}
}
func TestMTUBinarySearchAndTimeout(t *testing.T) {
	c := MTUConfig{Target: "127.0.0.1", MinMTU: 576, MaxMTU: 1500, TimeoutMS: 100}
	for _, threshold := range []int{576, 1280, 1492, 1500} {
		calls := 0
		probe := func(_ context.Context, p ping.Config, _ int) ping.Sample {
			calls++
			if !p.DF {
				t.Fatal("missing DF")
			}
			status := "packet_too_big"
			if p.Size+28 <= threshold {
				status = "success"
			}
			return ping.Sample{Status: status, RTTMs: .01}
		}
		r, err := mtuSearch(context.Background(), c, ping.Config{DF: true}, probe, nil)
		if err != nil || r.MTU != threshold || !r.Verified || calls > 12 {
			t.Fatalf("threshold %d: %+v %v calls%d", threshold, r, err, calls)
		}
		if r.CeilingReached != (threshold == 1500) {
			t.Fatal("wrong ceiling flag")
		}
	}
	r, err := mtuSearch(context.Background(), c, ping.Config{}, func(context.Context, ping.Config, int) ping.Sample { return ping.Sample{Status: "timeout"} }, nil)
	if err == nil || r.Verified || r.MTU != 0 {
		t.Fatal("timeout must remain indeterminate")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = mtuSearch(ctx, c, ping.Config{}, nil, nil); err != context.Canceled {
		t.Fatal(err)
	}
}
func TestSizeLimits(t *testing.T) {
	for _, c := range []SizeConfig{{Target: "127.0.0.1", StartSize: -1}, {Target: "127.0.0.1", StartSize: 100, EndSize: 50}, {Target: "127.0.0.1", StartSize: 1, EndSize: 8972, Step: 1}, {Target: "127.0.0.1", StartSize: 1, Count: 101}, {Target: "127.0.0.1", StartSize: 1, EndSize: 9001}} {
		if ValidateSize(c) == nil {
			t.Fatal(c)
		}
	}
	if ValidateSize(SizeConfig{Target: "127.0.0.1", StartSize: 32, Step: math.MaxInt}) == nil {
		t.Fatal("unbounded step accepted")
	}
	if err := ValidateSize(SizeConfig{Target: "127.0.0.1", StartSize: 32, EndSize: 1472, Step: 128, Count: 3}); err != nil {
		t.Fatal(err)
	}
}
func TestSweepCancellationAndConcurrency(t *testing.T) {
	before := runtime.NumGoroutine()
	ctx, cancel := context.WithCancel(context.Background())
	var active, peak atomic.Int32
	probe := func(ctx context.Context, _ ping.Config, _ int) ping.Sample {
		n := active.Add(1)
		defer active.Add(-1)
		for {
			old := peak.Load()
			if n <= old || peak.CompareAndSwap(old, n) {
				break
			}
		}
		<-ctx.Done()
		return ping.Sample{Status: "cancelled"}
	}
	targets := []string{}
	for i := 1; i < 255; i++ {
		targets = append(targets, fmt.Sprintf("10.0.0.%d", i))
	}
	done := make(chan error, 1)
	go func() { done <- sweepWith(ctx, SweepConfig{Concurrency: 8}, targets, probe, nil, nil) }()
	deadline := time.After(time.Second)
	for active.Load() < 8 {
		select {
		case <-deadline:
			t.Fatal("workers did not start")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel blocked")
	}
	if peak.Load() > 8 || active.Load() != 0 {
		t.Fatalf("concurrency: peak%d active%d", peak.Load(), active.Load())
	}
	for i := 0; i < 50 && runtime.NumGoroutine() > before+1; i++ {
		time.Sleep(time.Millisecond * 10)
	}
	if runtime.NumGoroutine() > before+1 {
		t.Fatal("worker goroutine leak")
	}
}
