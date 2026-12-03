package l3inventory

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"syscall"
	"time"
)

// Only test gateway candidates already inside an explicitly selected CIDR.
func reachableScopes(ctx context.Context, ips map[netip.Addr]string, reachable func(context.Context, netip.Addr) bool) []string {
	byScope := map[string]netip.Prefix{}
	for _, name := range ips {
		p, _ := netip.ParsePrefix(name)
		byScope[name] = p
	}
	var missing []string
	for name, p := range byScope {
		if p.Bits() >= 31 {
			continue
		}
		first := p.Addr().Next()
		last := p.Addr().As4()
		for bit := p.Bits(); bit < 32; bit++ {
			last[bit/8] |= 1 << uint(7-bit%8)
		}
		lastAddr := netip.AddrFrom4(last).Prev()
		if ctx.Err() != nil {
			break
		}
		if !reachable(ctx, first) && !reachable(ctx, lastAddr) {
			missing = append(missing, name)
		}
	}
	for _, s := range missing {
		for ip, id := range ips {
			if id == s {
				delete(ips, ip)
			}
		}
	}
	sort.Strings(missing)
	return missing
}
func gatewayReply(ctx context.Context, ip netip.Addr, source string) bool {
	ctx, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	dial := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}}
	result := make(chan bool, 2)
	for _, port := range []int{80, 443} {
		go func(p int) {
			c, e := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(p)))
			if e == nil {
				c.Close()
			}
			result <- e == nil || errors.Is(e, syscall.ECONNREFUSED)
		}(port)
	}
	for i := 0; i < 2; i++ {
		if <-result {
			return true
		}
	}
	return false
}
