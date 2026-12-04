// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"context"
	"net/netip"
	"slices"
	"testing"
)

func TestActiveRecorderConnectionsAndScopedProbe(t *testing.T) {
	source := "10.1.1.8"
	peers := ActiveSurveillancePeers(source, []Peer{
		{source, "10.2.1.3", 8000}, {source, "10.2.1.4", 37777}, {source, "10.2.1.5", 554},
		{source, "10.2.1.3", 443}, {source, "10.2.1.6", 22}, {"10.4.4.4", "10.2.1.7", 8000}, {source, "8.8.8.8", 443},
	})
	want := []netip.Addr{netip.MustParseAddr("10.2.1.3"), netip.MustParseAddr("10.2.1.4"), netip.MustParseAddr("10.2.1.5")}
	if !slices.Equal(peers, want) {
		t.Fatalf("active peers %v", peers)
	}
	r := surveySurveillance(context.Background(), netip.MustParsePrefix(source+"/24"), append(peers, peers[0], netip.MustParseAddr("10.1.1.9"), netip.MustParseAddr("8.8.8.8")), nil,
		func(_ context.Context, ip netip.Addr, from string) Device {
			if from != source {
				t.Error("selected source not used")
			}
			return Device{IP: ip.String(), RTT: 1}
		})
	if r.Attempted != 3 || r.Responded != 3 || len(r.Devices) != 3 {
		t.Fatalf("%+v", r)
	}
}
