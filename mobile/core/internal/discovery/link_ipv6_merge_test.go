// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"netpulse.mobile/internal/network"
	"strings"
	"testing"
)

func TestLinkLocalAugmentsOnlyUniqueHardware(t *testing.T) {
	const hardware = "02:01:02:03:04:05"
	const addr = "fe80::1:2ff:fe03:405"
	v6 := network.Device{IP: addr, LinkIPv6: addr, MAC: hardware, Method: "L2-IPv6"}
	v4 := network.Device{IP: "192.168.50.2", MAC: hardware, Method: "SADP"}
	got := mergeIPv6Rows([]network.Device{v6, v4})
	if len(got) != 1 || got[0].IP != v4.IP || got[0].LinkIPv6 != addr ||
		!strings.Contains(got[0].Method, "SADP") || !strings.Contains(got[0].Method, "L2-IPv6") {
		t.Fatal(got)
	}
	clone := v4
	clone.IP = "192.168.50.3"
	if got = mergeIPv6Rows([]network.Device{v6, v4, clone}); len(got) != 3 {
		t.Fatal(got)
	}
}
