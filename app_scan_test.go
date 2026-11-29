package main

import (
	"context"
	"net"
	"netpulse/internal/scanner"
	"strconv"
	"testing"
)

func TestAssetHistoryPermitAndPagePacket(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	a := NewApp()
	ctx := context.Background()
	a.startup(ctx)
	defer a.shutdown(ctx)
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	go func() {
		c, e := l.Accept()
		if e == nil {
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	if _, e = a.checkScanPermit(ctx, "127.0.0.1", n); e == nil {
		t.Fatal("unselected target")
	}
	if e = a.SetServicePermit(scanner.Endpoint{Target: "127.0.0.1", Port: n, Protocol: "tcp"}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.checkScanPermit(ctx, "localhost", n); e == nil {
		t.Fatal("mismatched target")
	}
	result, e := a.checkScanPermit(ctx, "127.0.0.1", n)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.checkScanPermit(ctx, "127.0.0.1", n); e == nil {
		t.Fatal("permit replay")
	}
	rows, e := a.RecentScans()
	if e != nil || len(rows) != 1 || rows[0].ID != result.SessionID {
		t.Fatal(rows, e)
	}
	if _, e = a.AIPacket("scanner", result.SessionID, 0); e != nil {
		t.Fatal(e)
	}
}
