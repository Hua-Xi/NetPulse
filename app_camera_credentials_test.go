package main

import (
	"net/netip"
	"slices"
	"testing"
)

func TestCameraDirectSubnetUsesEveryEnabledInterface(t *testing.T) {
	prefixes := []netip.Prefix{netip.MustParsePrefix("192.168.10.0/24"), netip.MustParsePrefix("10.8.6.128/25")}
	ips := []string{"192.168.1.64", "192.168.10.64", "10.8.6.174", "10.8.6.16"}
	want := []string{"192.168.1.64", "10.8.6.16"}
	if off := cameraOffSubnet(ips, prefixes); !slices.Equal(off, want) {
		t.Fatalf("off-link devices = %v, want %v", off, want)
	}
}
