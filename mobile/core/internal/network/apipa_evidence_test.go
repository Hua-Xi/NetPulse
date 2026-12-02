// SPDX-License-Identifier: GPL-3.0-only
package network

import "testing"

func TestLinkLocalAddressAloneIsNotDHCPLeaseEvidence(t *testing.T) {
	var n Network
	link := Interface{Name: "usb0", Index: 8, NetworkID: "44", IP: "169.254.250.250", Prefix: 16, Transport: "ethernet"}
	if err := n.SetNative(Links{Interfaces: []Interface{link}}); err != nil {
		t.Fatal(err)
	}
	got := n.Links().Interfaces[0]
	if got.LeaseIP != "" || got.DHCPServer != "" {
		t.Fatal(got)
	}
	for _, bad := range []Interface{
		{Name: "wifi", IP: link.IP, LeaseIP: link.IP},
		{Name: "wifi", IP: link.IP, LeaseIP: "10.0.0.3", DHCPServer: "10.0.0.1"},
		{Name: "wifi", IP: link.IP, DHCPServer: "::"},
	} {
		if err := n.SetNative(Links{Interfaces: []Interface{bad}}); err == nil {
			t.Fatal(bad)
		}
		if n.Links().Interfaces[0].Name != "usb0" {
			t.Fatal("invalid snapshot displaced previous evidence")
		}
	}
	link.LeaseIP = link.IP
	link.DHCPServer = "169.254.1.1"
	if err := n.SetNative(Links{Interfaces: []Interface{link}}); err != nil {
		t.Fatal(err)
	}
	if n.Links().Interfaces[0].DHCPServer != link.DHCPServer {
		t.Fatal("lost system evidence")
	}
}
