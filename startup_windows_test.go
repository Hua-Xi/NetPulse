//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestColdStartGateSerializesUntilReady(t *testing.T) {
	name := fmt.Sprintf("netpulse-unit-%d-%d", os.Getpid(), time.Now().UnixNano())
	first, e := startupGate(name, 2000)
	if e != nil {
		t.Fatal(e)
	}
	defer first()
	if second, e := startupGate(name, 25); !errors.Is(e, context.DeadlineExceeded) {
		if second != nil {
			second()
		}
		t.Fatalf("second cold launch got %v", e)
	}
	first()
	first()
	next, e := startupGate(name, 1000)
	if e != nil {
		t.Fatal(e)
	}
	next()
}
