package diag

import (
	"netpulse/internal/envcheck"
	"testing"
)

func TestTunnelEvidence(t *testing.T) {
	n := []envcheck.Adapter{{Name: "tun0", Up: true, Addresses: []string{"198.18.0.1/15"}}}
	if TunnelHint(n, "198.18.0.2") == "" || TunnelHint(n, "8.8.8.8") != "" {
		t.Fatal("first hop attribution")
	}
	n[0].Up = false
	if TunnelHint(n, "198.18.0.1") != "" {
		t.Fatal("inactive adapter")
	}
}
