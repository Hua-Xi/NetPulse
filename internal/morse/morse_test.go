package morse

import (
	"context"
	"net/netip"
	"testing"
	"time"
)

func TestPatternAndBounds(t *testing.T) {
	for i, w := range map[int]bool{0: true, 1199: true, 1200: false, 1799: false, 1800: true, 2199: true, 2200: false, 3399: false, 3400: true} {
		if lit(time.Duration(i)*time.Millisecond) != w {
			t.Fatal(i)
		}
	}
	p := netip.MustParsePrefix("192.168.1.12/24")
	for _, ip := range []string{"192.168.1.255", "192.168.1.0", "192.168.1.12", "192.168.2.1"} {
		if onLink(p, netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	if !onLink(p, netip.MustParseAddr("192.168.1.2")) {
		t.Fatal("peer")
	}
	if _, e := Run(context.Background(), 0, "192.168.1.1", 61); e == nil {
		t.Fatal("time cap")
	}
	ctx, stop := context.WithCancel(context.Background())
	n := 0
	r := pulses(ctx, time.Second, func(context.Context, int) bool { n++; stop(); return true })
	if r.Sent != 1 || r.Replies != 1 || n != 1 {
		t.Fatal(r)
	}
}
