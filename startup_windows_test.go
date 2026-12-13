//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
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

func TestWebViewMissingRuntimeHasOfflineSteps(t *testing.T) {
	m := webViewMessages()
	for _, word := range []string{"Microsoft Edge WebView2", "安装或更新", "重新打开网脉", "现场没网", "微软官网", "独立安装程序", "x64"} {
		if !strings.Contains(m.ContactAdmin, word) {
			t.Fatalf("missing %q in startup guidance", word)
		}
	}
	if !strings.Contains(m.Error, "网脉") || strings.Contains(m.ContactAdmin, "点击确定") || !strings.Contains(m.WebView2ProcessCrash, "重新打开") {
		t.Fatal("wrong action for error-only build")
	}
}
