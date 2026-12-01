package discovery

import (
	"context"
	"net"
	"net/netip"
	"time"
)

// DirectedONVIF sends one existing discovery probe to the selected device. Some devices only answer multicast.
func DirectedONVIF(ctx context.Context, local, target netip.Addr) bool {
	ctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	list, err := probes()
	if err != nil {
		return false
	}
	for _, p := range list {
		if p.name != "ONVIF" {
			continue
		}
		dialer := net.Dialer{LocalAddr: &net.UDPAddr{IP: local.AsSlice()}}
		conn, err := dialer.DialContext(ctx, "udp4", net.JoinHostPort(target.String(), "3702"))
		if err != nil {
			return false
		}
		defer conn.Close()
		deadline, _ := ctx.Deadline()
		_ = conn.SetDeadline(deadline)
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		if _, err = conn.Write(p.data); err != nil {
			return false
		}
		buf := make([]byte, 32769)
		n, err := conn.Read(buf)
		return err == nil && len(Parse("ONVIF", buf[:n], target.String())) > 0
	}
	return false
}
