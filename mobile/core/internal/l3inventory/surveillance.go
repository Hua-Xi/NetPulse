// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"context"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"sync"
)

type Peer struct {
	Source, Address string
	Port            int
}

// ActiveSurveillancePeers returns endpoints of existing connections on the selected interface.
func ActiveSurveillancePeers(source string, peers []Peer) []netip.Addr {
	strong, web := map[netip.Addr]bool{}, map[netip.Addr]bool{}
	for _, peer := range peers {
		if peer.Source != source || peer.Address == source || !privateIP(peer.Address) {
			continue
		}
		ip, _ := netip.ParseAddr(peer.Address)
		switch peer.Port {
		case 8000, 37777, 554:
			strong[ip] = true
		case 80, 443:
			web[ip] = true
		}
	}
	for ip := range strong {
		delete(web, ip)
	}
	var out []netip.Addr
	for _, set := range []map[netip.Addr]bool{strong, web} {
		var addresses []netip.Addr
		for ip := range set {
			addresses = append(addresses, ip)
		}
		sort.Slice(addresses, func(i, j int) bool { return addresses[i].Less(addresses[j]) })
		out = append(out, addresses...)
	}
	return out[:min(64, len(out))]
}

type SurveillanceResult struct {
	Devices              []Device
	Attempted, Responded int
	Skipped              []string
}

// SurveySurveillance limits active tests to existing peers and explicitly supplied private addresses.
func SurveySurveillance(ctx context.Context, local netip.Prefix, approved string, peers []netip.Addr) (SurveillanceResult, error) {
	if !local.IsValid() || !privateIP(local.Addr().String()) {
		return SurveillanceResult{}, errors.New("请选择拥有局域网 IPv4 的网卡")
	}
	approvedIPs, err := scope(approved)
	if err != nil {
		return SurveillanceResult{}, err
	}
	if len(approvedIPs) > 254 {
		return SurveillanceResult{}, errors.New("每轮补充网段最多 254 个主机地址，请缩小范围后重试")
	}
	skipped := reachableScopes(ctx, approvedIPs, func(ctx context.Context, ip netip.Addr) bool {
		return gatewayReply(ctx, ip, local.Addr().String())
	})
	all := append([]netip.Addr(nil), peers...)
	explicit := make([]netip.Addr, 0, len(approvedIPs))
	for ip := range approvedIPs {
		explicit = append(explicit, ip)
	}
	sort.Slice(explicit, func(i, j int) bool { return explicit[i].Less(explicit[j]) })
	all = append(all, explicit...)
	return surveySurveillance(ctx, local, all, skipped, func(ctx context.Context, ip netip.Addr, source string) Device {
		return observePorts(ctx, ip, source, []int{80, 443, 8000, 37777}, true)
	}), nil
}

func surveySurveillance(ctx context.Context, local netip.Prefix, targets []netip.Addr, skipped []string, probe func(context.Context, netip.Addr, string) Device) SurveillanceResult {
	var report SurveillanceResult
	report.Skipped = skipped
	items := make(chan netip.Addr, len(targets))
	dedup := map[netip.Addr]bool{}
	for _, ip := range targets {
		if !local.Contains(ip) && privateIP(ip.String()) && !dedup[ip] {
			dedup[ip] = true
			items <- ip
		}
	}
	close(items)
	var wg sync.WaitGroup
	var lock sync.Mutex
	for range min(6, len(dedup)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range items {
				if ctx.Err() != nil {
					return
				}
				d := probe(ctx, ip, local.Addr().String())
				lock.Lock()
				report.Attempted++
				if d.RTT > 0 || len(d.Evidence) > 0 {
					report.Responded++
					report.Devices = append(report.Devices, d)
				}
				lock.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Slice(report.Devices, func(i, j int) bool { return strings.Compare(report.Devices[i].IP, report.Devices[j].IP) < 0 })
	return report
}
