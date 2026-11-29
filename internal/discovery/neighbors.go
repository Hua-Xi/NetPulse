package discovery

import (
	"context"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
	"sync"
)

func neighbors(ctx context.Context, a Adapter, record func(Device)) error {
	seen := map[string]bool{}
	for _, s := range a.Prefixes {
		p, e := netip.ParsePrefix(s)
		if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() {
			continue
		}
		if p.Bits() < 24 {
			p = netip.PrefixFrom(p.Addr(), 24)
		}
		source := p.Addr().String()
		start := p.Masked().Addr()
		var ips []string
		for ip := start; p.Contains(ip); ip = ip.Next() {
			if ip.String() != source && (p.Bits() >= 31 || ip != start && p.Contains(ip.Next())) && !seen[ip.String()] {
				ips = append(ips, ip.String())
				seen[ip.String()] = true
			}
		}
		var wg sync.WaitGroup
		for k := 0; k < min(12, len(ips)); k++ {
			wg.Add(1)
			go func(k int) {
				defer wg.Done()
				for i := k; i < len(ips) && ctx.Err() == nil; i += 12 {
					if ping.Probe(ctx, ping.Config{Target: ips[i], Source: source, Protocol: "icmp", Size: 32, TTL: 64, TimeoutMS: 160}, 1).Status == "success" {
						record(Device{IP: ips[i], Protocols: []string{"Ping"}})
					}
				}
			}(k)
		}
		read := func() {
			rows, _ := envcheck.ARPForInterface(ctx, a.Index)
			for ip, mac := range rows {
				v, e := netip.ParseAddr(ip)
				if e == nil && p.Contains(v) && v.IsGlobalUnicast() && mac != "ff:ff:ff:ff:ff:ff" {
					record(Device{IP: ip, MAC: mac, Protocols: []string{"ARP"}})
				}
			}
		}
		read()
		wg.Wait()
		read()
		break
	}
	return ctx.Err()
}
