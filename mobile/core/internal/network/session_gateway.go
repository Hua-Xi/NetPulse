// SPDX-License-Identifier: GPL-3.0-only
package network

import (
	"context"
	"errors"
	"net/netip"
	"os/exec"
	"syscall"
	"time"
)

// SessionGatewayEcho uses the local address and gateway from the same native
// adapter snapshot. A directly connected subnet can have no default gateway.
func SessionGatewayEcho(source, gateway string) func(context.Context) (time.Duration, error) {
	local, e := netip.ParseAddr(source)
	dest, err := netip.ParseAddr(gateway)
	if e != nil || err != nil || !local.Is4() || !dest.Is4() || local == dest || !(local.IsGlobalUnicast() || local.IsLinkLocalUnicast()) || !(dest.IsGlobalUnicast() || dest.IsLinkLocalUnicast()) {
		return nil
	}
	return func(parent context.Context) (time.Duration, error) {
		ctx, cancel := context.WithTimeout(parent, 450*time.Millisecond)
		defer cancel()
		start := time.Now()
		err := echoFrom(ctx, dest.AsSlice(), source, 12)
		if err != nil && ctx.Err() == nil && systemPingAvailable && (errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPROTONOSUPPORT)) {
			err = exec.CommandContext(ctx, "/system/bin/ping", "-n", "-I", local.String(), "-c", "1", "-W", "1", dest.String()).Run()
		}
		if err != nil {
			if ctx.Err() != nil {
				return 0, ctx.Err()
			}
			return 0, err
		}
		return time.Since(start), nil
	}
}
