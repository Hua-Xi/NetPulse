//go:build !windows && !linux

package discovery

import (
	"context"
	"net/netip"
)

func readIPv6Neighbors(index int) []ipv6Neighbor { return nil }

func nativeMulticastEcho(context.Context, netip.Addr, int) netip.Addr { return netip.Addr{} }
