// SPDX-License-Identifier: GPL-3.0-only
package envcheck

import (
	"net/netip"
	"testing"
)

func TestIPv4DefaultsPreferPhysicalGateway(t *testing.T) {
	adapters := []Adapter{
		{Name: "Meta", Index: 1, Up: true, Addresses: []string{"198.18.0.1/15"}, Gateways: []string{"198.18.0.2"}},
		{Name: "本地连接", description: "Wintun Userspace Tunnel", Index: 2, Up: true, physical: true,
			Addresses: []string{"10.10.10.2/24"}, Gateways: []string{"10.10.10.1"}},
		{Name: "以太网", Index: 3, Up: true, physical: true, Addresses: []string{"172.16.9.2/24", "169.254.3.21/16"}},
		{Name: "WLAN", Index: 4, Up: true, physical: true,
			Addresses: []string{"169.254.2.3/16", "198.19.10.1/15", "192.168.0.106/24"}, Gateways: []string{"192.168.0.1"}},
		{Name: "已断开", Index: 5, physical: true, Addresses: []string{"192.168.7.2/24"}, Gateways: []string{"192.168.7.1"}},
	}
	rows := linkChoices(adapters, 1, nil)
	if len(rows) != 2 {
		t.Fatalf("expected only the two usable physical addresses, got %+v", rows)
	}
	if link := rows[0].link(); link.Name != "WLAN" || link.Source != "192.168.0.106" || link.Gateway != "192.168.0.1" {
		t.Fatalf("incorrect default network despite a TUN default route: %+v", link)
	}
	fallback := linkChoices(adapters[:2], 1, func(ip netip.Addr) bool { return ip.IsPrivate() || ip.IsLinkLocalUnicast() })
	if len(fallback) != 1 || fallback[0].link().Source != "10.10.10.2" {
		t.Fatalf("no usable physical adapter should preserve a valid fallback: %+v", fallback)
	}
	if got := linkChoices([]Adapter{{Name: "以太网", Index: 3, Up: true, physical: true, Addresses: []string{"169.254.3.21/16"}}}, 1, nil); len(got) != 1 {
		t.Fatal("APIPA-only interface must still be visible as a fallback")
	}
}

func TestIPv4DefaultChoosesAddressOnGatewaySubnet(t *testing.T) {
	rows := linkChoices([]Adapter{{Name: "WLAN", Index: 4, Up: true, physical: true,
		Addresses: []string{"172.16.1.20/24", "192.168.0.106/24"}, Gateways: []string{"fe80::1", "192.168.0.1"}}}, 4, nil)
	if len(rows) != 2 || rows[0].link().Source != "192.168.0.106" {
		t.Fatalf("picked an address outside the gateway subnet: %+v", rows)
	}
}
