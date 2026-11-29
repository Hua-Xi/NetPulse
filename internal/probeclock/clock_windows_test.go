//go:build windows

package probeclock

import (
	"sync/atomic"
	"testing"
	"time"
)

var spin atomic.Uint64

func TestQPCResolvesSubMillisecondBusyLoop(t *testing.T) {
	_ = Now()
	if frequency <= 0 {
		t.Fatal("Windows high-resolution performance counter unavailable")
	}
	var elapsed time.Duration
	for attempt := 0; attempt < 100; attempt++ {
		start := Now()
		for i := 0; i < 5000; i++ {
			spin.Add(uint64(i))
		}
		elapsed = Since(start)
		if elapsed > 0 && elapsed < time.Millisecond {
			t.Logf("QPC frequency%dHz resolved busy loop in%s", frequency, elapsed)
			return
		}
	}
	t.Fatalf("failed to resolve a positive submillisecond interval; last=%s frequency%d", elapsed, frequency)
}
