// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
)

// The destination comes from the selected adapter's OS-reported gateway list.
func (a *App) sessionGatewayEcho(index int, local string) func(context.Context) (time.Duration, error) {
	if index <= 0 {
		return nil
	}
	var gateway netip.Addr
	for value := range envcheck.Gateways(index) {
		ip, e := netip.ParseAddr(value)
		if e == nil && ip.Is4() && (ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast()) && ip.String() != local && (!gateway.IsValid() || ip.Less(gateway)) {
			gateway = ip
		}
	}
	if !gateway.IsValid() {
		return nil
	}
	cfg := ping.Config{Target: gateway.String(), Address: gateway.String(), Source: local, Protocol: "icmp", TimeoutMS: 450, Count: 1}
	return func(ctx context.Context) (time.Duration, error) {
		s := ping.Probe(ctx, cfg, 1)
		if s.Status != "success" {
			return 0, errors.New("网关未回应 ICMP")
		}
		return time.Duration(s.RTTMs * float64(time.Millisecond)), nil
	}
}
