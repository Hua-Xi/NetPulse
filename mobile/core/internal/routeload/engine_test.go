// SPDX-License-Identifier: GPL-3.0-only

package routeload

import (
	"context"
	"errors"
	"io"
	"reflect"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

func TestStageThresholdsAndSmallSamples(t *testing.T) {
	base := 16 * time.Millisecond
	ms := time.Millisecond
	for _, tc := range []struct {
		name    string
		samples samples
		low     stageOutcome
		extreme stageOutcome
	}{
		{"P90 ignores one isolated tail sample", samples{rtt: []time.Duration{1 * ms, 1 * ms, 1 * ms, 1 * ms, 1 * ms, 1 * ms, 1 * ms, 1 * ms, 1 * ms, 250 * ms}}, success, success},
		{"relative mild", samples{rtt: []time.Duration{41 * ms}}, delay, success},
		{"relative extreme", samples{rtt: []time.Duration{61 * ms}}, delay, delay},
		{"few short failures", samples{probes: 3, failed: 2}, success, success},
		{"short mild rate", samples{probes: 200, failed: 3}, shortFailure, success},
		{"short extreme rate", samples{probes: 90, failed: 3}, shortFailure, shortFailure},
		{"few missing echoes", samples{echoes: 3, lost: 2}, success, success},
		{"UDP mild rate", samples{echoes: 120, lost: 3}, udpLoss, success},
		{"UDP extreme rate", samples{echoes: 90, lost: 3}, udpLoss, udpLoss},
		{"guard strict", samples{watchBad: 2}, watchFailure, watchFailure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.samples.threshold(false, base); got != tc.low {
				t.Errorf("low threshold: got %d, want %d", got, tc.low)
			}
			if got := tc.samples.threshold(true, base); got != tc.extreme {
				t.Errorf("extreme threshold: got %d, want %d", got, tc.extreme)
			}
		})
	}
	if m := (samples{rtt: []time.Duration{101 * ms}}).threshold(false, 50*ms); m != delay {
		t.Fatalf("absolute threshold did not fire: %v", m)
	}
}

func TestPresetsModesAndLimits(t *testing.T) {
	if !reflect.DeepEqual(stages(false, false), []int{5, 10, 20, 35, 50, 80}) ||
		!reflect.DeepEqual(stages(false, true), []int{5, 10, 20, 35, 50, 80, 120, 200, 300}) ||
		!reflect.DeepEqual(stages(true, false), []int{5, 10, 20, 35, 50}) ||
		!reflect.DeepEqual(stages(true, true), []int{5, 10, 20, 35, 50, 80, 100}) {
		t.Fatal("stage limits changed")
	}
	m := NewManager()
	fake := &fakeTransport{}
	if err := m.Start(context.Background(), Config{Mode: "extreme"}, fake, nil); err == nil {
		t.Fatal("extreme mode started without confirmation")
	}
	if fake.created.Load() != 0 || m.Status().Running {
		t.Fatal("configuration validation started traffic")
	}
	for _, err := range []error{syscall.EMFILE, syscall.ENFILE, syscall.EADDRNOTAVAIL, syscall.Errno(10048)} {
		if !localLimit(err) {
			t.Errorf("local resource limit not identified: %v", err)
		}
	}
	if localLimit(syscall.ECONNREFUSED) {
		t.Fatal("peer refusal was called local exhaustion")
	}
}

type fakeTransport struct {
	active, created  atomic.Int32
	delayAfter       int32
	failAfter        int32
	started          atomic.Bool
	blackhole        bool
	blockDuringBurst chan struct{}
	burstStarted     sync.Once
	inFlight         atomic.Int32
}

type fakeHold struct {
	fake *fakeTransport
	once sync.Once
}

func (h *fakeHold) Close() error {
	h.once.Do(func() { h.fake.active.Add(-1) })
	return nil
}

func (f *fakeTransport) Hold(context.Context) (io.Closer, error) {
	f.started.Store(true)
	if f.failAfter > 0 && f.active.Load() >= f.failAfter {
		return nil, syscall.EMFILE
	}
	f.created.Add(1)
	f.active.Add(1)
	return &fakeHold{fake: f}, nil
}

func (f *fakeTransport) Probe(context.Context) (time.Duration, error) {
	if f.delayAfter > 0 && f.active.Load() >= f.delayAfter {
		return 180 * time.Millisecond, nil
	}
	return 5 * time.Millisecond, nil
}

func (f *fakeTransport) Echo(context.Context) (time.Duration, error) {
	return 5 * time.Millisecond, nil
}

func (f *fakeTransport) Burst(ctx context.Context, _ bool, _ int) error {
	f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	if f.blockDuringBurst != nil {
		f.burstStarted.Do(func() { close(f.blockDuringBurst) })
		<-ctx.Done()
		return ctx.Err()
	}
	if f.blackhole {
		return errors.New("本轮未能传输")
	}
	return nil
}

func (f *fakeTransport) Close() error { return nil }

var shortClock = timing{
	// Keep a real pacing window even in the shortened test. Very short burst
	// periods make the fixture resolve against host timer jitter instead of load.
	stage: 2 * time.Second, ramp: 250 * time.Millisecond, interval: 50 * time.Millisecond,
	confirm: 160 * time.Millisecond, sample: 25 * time.Millisecond, tick: 10 * time.Millisecond,
	timeout: 100 * time.Millisecond,
}

func waitUntilDone(t *testing.T, m *Manager) Result {
	t.Helper()
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-time.After(8 * time.Second):
			t.Fatal("route load test did not return")
		}
	}
	return m.Status()
}

func TestStageHoldRetentionAndConfirmation(t *testing.T) {
	m := &Manager{timing: shortClock}
	wire := &fakeTransport{delayAfter: 85}
	if err := m.Start(context.Background(), Config{Scenario: "light"}, wire, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	result := waitUntilDone(t, m)
	if result.Stable != 5 || result.AtLeast || result.Reason != delay.reason() ||
		len(result.Rows) != 2 || result.Rows[0].Feel != "流畅" || result.Rows[1].Feel != "明显卡顿" {
		t.Fatalf("wrong sustained-issue result: %+v", result)
	}
	if wire.active.Load() != 0 || wire.created.Load() < wire.delayAfter || wire.created.Load() > 100 {
		t.Fatalf("did not retain incremental holds: active %d, created %d", wire.active.Load(), wire.created.Load())
	}
}

func TestRunnerStopsImmediatelyOnLocalExhaustion(t *testing.T) {
	m := &Manager{timing: shortClock}
	wire := &fakeTransport{failAfter: 61}
	if err := m.Start(context.Background(), Config{Scenario: "light"}, wire, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	result := waitUntilDone(t, m)
	if result.Stable != 5 || !result.AtLeast || result.Reason != localReason || wire.active.Load() != 0 {
		t.Fatalf("wrong local exhaustion result: %+v, active %d", result, wire.active.Load())
	}
}

func TestManualStopReturnsWithWorkersAndHoldsReleased(t *testing.T) {
	m := NewManager()
	wire := &fakeTransport{blockDuringBurst: make(chan struct{})}
	if err := m.Start(context.Background(), Config{}, wire, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	select {
	case <-wire.blockDuringBurst:
	case <-time.After(3 * time.Second):
		t.Fatal("test never began sending")
	}
	stopped := make(chan struct{})
	go func() { m.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("stopping exceeded 500 ms")
	}
	if wire.inFlight.Load() != 0 || wire.active.Load() != 0 || m.Status().Running {
		t.Fatal("work continued after stop")
	}
}

func TestDeliveryRequiresEachTrafficClass(t *testing.T) {
	all := samples{probes: 20, echoes: 20, downBytes: 350, upBytes: 350}
	if !delivered(all, 20, 20, 1000, 1000, time.Second) {
		t.Fatal("full mixed load was not accepted")
	}
	for _, drop := range []func(*samples){
		func(v *samples) { v.probes = 17 },
		func(v *samples) { v.echoes = 17 },
		func(v *samples) { v.downBytes = 300 },
		func(v *samples) { v.upBytes = 300 },
	} {
		test := all
		drop(&test)
		if delivered(test, 20, 20, 1000, 1000, time.Second) {
			t.Fatal("test accepted a stage with a missing traffic class")
		}
	}
}

func TestUnderDeliveredStageIsNotReportedStable(t *testing.T) {
	m := &Manager{timing: shortClock}
	wire := &fakeTransport{blackhole: true}
	if err := m.Start(context.Background(), Config{Scenario: "light"}, wire, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	result := waitUntilDone(t, m)
	if result.Stable != 0 || result.Reason != underDelivered.reason() || result.AtLeast || wire.active.Load() != 0 {
		t.Fatalf("under-delivered stage reported as capacity: %+v", result)
	}
}
