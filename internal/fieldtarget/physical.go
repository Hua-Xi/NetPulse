// Package fieldtarget selects an address for local read-only diagnostics.
package fieldtarget

import (
	"errors"
	"net/netip"
	"netpulse/internal/envcheck"
	"sort"
)

type Selection struct {
	Interface string `json:"interface"`
	Source    string `json:"source"`
	CIDR      string `json:"cidr"`
}

func Select(adapters []envcheck.Adapter, ipv6 bool, physical func(int) bool) (Selection, error) {
	var candidates []envcheck.Adapter
	for _, a := range adapters {
		if a.Up && physical(a.Index) {
			candidates = append(candidates, a)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		x, y := candidates[i], candidates[j]
		if (len(x.Gateways) > 0) != (len(y.Gateways) > 0) {
			return len(x.Gateways) > 0
		}
		return x.Index < y.Index
	})
	benchmark := netip.MustParsePrefix("198.18.0.0/15")
	for _, a := range candidates {
		for _, ip := range a.Addresses {
			p, err := netip.ParsePrefix(ip)
			if err != nil {
				continue
			}
			addr := p.Addr()
			if addr.Is6() != ipv6 || !addr.IsGlobalUnicast() || addr.IsLinkLocalUnicast() || addr.IsLoopback() || benchmark.Contains(addr) {
				continue
			}
			return Selection{a.Name, addr.String(), p.Masked().String()}, nil
		}
	}
	return Selection{}, errors.New("没有找到已连接且有可用地址的物理网卡，请检查网线、Wi-Fi 或手动选择源地址")
}
