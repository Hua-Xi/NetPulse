//go:build windows

package probeclock

import (
	"testing"
	"time"
)

func TestQPCResolvesSubMillisecondBusyLoop(t *testing.T) {
	start := Now()
	if !start.qpc || frequency <= 1000 {
		t.Fatalf("QPC unavailable or too coarse: %d Hz", frequency)
	}
	// Exercise the live counter without imposing a deadline on the scheduler.
	for Now().ticks == start.ticks {
	}
	if Since(start) <= 0 {
		t.Fatal("counter did not advance")
	}
	// The same conversion used by Since must preserve a fractional millisecond.
	ticks := (frequency + 1999) / 2000
	d := ticksToDuration(ticks, frequency)
	if d <= 0 || d >= time.Millisecond {
		t.Fatalf("%d ticks resolved to %s", ticks, d)
	}
}
