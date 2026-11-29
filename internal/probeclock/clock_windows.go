//go:build windows

// Package probeclock measures elapsed probe time independently of the Go
// runtime's Windows clock resolution. Wall dates remain the caller's concern.
package probeclock

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	queryCounter   = kernel32.NewProc("QueryPerformanceCounter")
	queryFrequency = kernel32.NewProc("QueryPerformanceFrequency")
	frequencyOnce  sync.Once
	frequency      int64
)

// Instant carries a QPC counter plus a fallback for the unlikely event that a
// system API is unavailable. It must only be compared with Since, not wall time.
type Instant struct {
	fallback time.Time
	ticks    int64
	qpc      bool
}

func initFrequency() {
	frequencyOnce.Do(func() {
		if queryCounter.Find() != nil || queryFrequency.Find() != nil {
			return
		}
		var f int64
		ok, _, _ := queryFrequency.Call(uintptr(unsafe.Pointer(&f)))
		if ok != 0 && f > 0 {
			frequency = f
		}
	})
}

// Now uses QueryPerformanceCounter, whose frequency is constant across
// processors. This avoids Go 1.22's coarse Windows runtime nanotime ticks.
// https://learn.microsoft.com/en-us/windows/win32/api/profileapi/nf-profileapi-queryperformancecounter
// https://learn.microsoft.com/en-us/windows/win32/api/profileapi/nf-profileapi-queryperformancefrequency
func Now() Instant {
	t := Instant{fallback: time.Now()}
	initFrequency()
	if frequency > 0 {
		ok, _, _ := queryCounter.Call(uintptr(unsafe.Pointer(&t.ticks)))
		t.qpc = ok != 0
	}
	return t
}

func Since(start Instant) time.Duration {
	if start.qpc && frequency > 0 {
		var current int64
		ok, _, _ := queryCounter.Call(uintptr(unsafe.Pointer(&current)))
		if ok != 0 && current >= start.ticks {
			// Subtract integer counters first, avoiding precision loss from a large
			// uptime. Floating conversion of this short delta avoids multiplication
			// overflow and has far more precision than the 0.01ms display unit.
			return ticksToDuration(current-start.ticks, frequency)
		}
	}
	return time.Since(start.fallback)
}

func ticksToDuration(ticks, hz int64) time.Duration {
	return time.Duration(float64(ticks) * float64(time.Second) / float64(hz))
}
