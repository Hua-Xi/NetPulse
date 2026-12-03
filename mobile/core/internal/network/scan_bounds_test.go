// SPDX-License-Identifier: GPL-3.0-only
package network

import (
	"context"
	"net"
	"net/netip"
	"testing"
)

func TestScanBoundsLocalRange(t *testing.T) {
	link := Interface{Name: "eth0", IP: "10.10.20.75", Prefix: 25}
	for _, tt := range []struct {
		input, wantFirst, wantScope string
		wantCount                   int
	}{
		{"10.10.20.1-50", "10.10.20.1", "10.10.20.1-50", 50},
		{"10.10.20.1-1", "10.10.20.1", "10.10.20.1-1", 1},
		{"10.10.20.91/24", "10.10.20.1", "10.10.20.0/24", 254},
		{"10.10.20.91/31", "10.10.20.90", "10.10.20.90/31", 2},
		{"10.10.20.91/32", "10.10.20.91", "10.10.20.91/32", 1},
	} {
		first, n, scope, err := scanBounds(tt.input, link)
		if err != nil || first != netip.MustParseAddr(tt.wantFirst) || n != tt.wantCount || scope != tt.wantScope {
			t.Errorf("%s: %v %d %q %v", tt.input, first, n, scope, err)
		}
	}
	for _, raw := range []string{"10.10.20.75-1", "10.10.20.1-128", "10.10.21.1-50", "10.10.20.1-256", "10.10.20.1-1/24", "10.10.20.1-01", "8.8.8.1-20", "10.0.0.0/8"} {
		if _, _, _, e := scanBounds(raw, link); e == nil {
			t.Errorf("accepted %s", raw)
		}
	}
	if _, _, _, err := scanBounds("10.10.20.1-50", Interface{}); err == nil {
		t.Error("accepted range without selected link")
	}
}

func TestReviewKeepsToSelectedTailRange(t *testing.T) {
	link := Interface{Name: "eth0", IP: "10.10.20.75", Prefix: 25}
	known := []string{"10.10.20.10", "10.10.20.8"}
	report, err := scanWithKnown(context.Background(), "10.10.20.9-11", link, known,
		func(_ context.Context, address net.IPAddr, _ int, timing probeTiming) ProbeResult {
			switch address.IP.String() {
			case "10.10.20.9", "10.10.20.11":
				return ProbeResult{Online: true}
			case "10.10.20.10":
				return ProbeResult{Online: timing.tcp == reviewProbeTiming.tcp}
			default:
				t.Errorf("probe outside requested range: %v", address)
				return ProbeResult{}
			}
		}, func() map[string]string { return map[string]string{"10.10.20.12": "02:00:00:00:00:12"} })
	if err != nil || !report.Completed || len(report.Devices) != 3 || report.Scope != "10.10.20.9-11" {
		t.Fatalf("report %+v, err %v", report, err)
	}
	for index, want := range []string{"10.10.20.9", "10.10.20.10", "10.10.20.11"} {
		if d := report.Devices[index]; d.IP != want || d.State != "online" {
			t.Errorf("unexpected result at %d: %+v", index, d)
		}
	}
}
