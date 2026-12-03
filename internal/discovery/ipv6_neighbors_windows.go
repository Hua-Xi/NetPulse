// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"context"
	"net/netip"
	"strconv"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
)

func readIPv6Neighbors(index int) []ipv6Neighbor {
	rows := envcheck.IPv6Neighbors(index)
	out := make([]ipv6Neighbor, 0, len(rows))
	for addr, hardware := range rows {
		out = append(out, ipv6Neighbor{netip.MustParseAddr(addr), hardware})
	}
	return out
}

// Windows' ICMP helper is available without opening a raw socket.
func nativeMulticastEcho(ctx context.Context, source netip.Addr, index int) netip.Addr {
	zone := "%" + strconv.Itoa(index)
	result := ping.Probe(ctx, ping.Config{Target: "ff02::1" + zone, Source: source.String() + zone, Protocol: "icmp", Size: 16, TTL: 1, TimeoutMS: 800}, 1)
	if result.Status != "success" {
		return netip.Addr{}
	}
	addr, _ := netip.ParseAddr(result.Address)
	return addr
}
