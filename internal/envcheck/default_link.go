// SPDX-License-Identifier: GPL-3.0-only
package envcheck

import (
	"errors"
	"net"
	"net/netip"
	"sort"
	"strings"
)

var benchmarkIPv4 = netip.MustParsePrefix("198.18.0.0/15")

type linkChoice struct {
	adapter Adapter
	prefix  netip.Prefix
	gateway netip.Addr
	rank    int
}

func virtualAdapter(name string) bool {
	name = strings.ToLower(name)
	for _, term := range []string{"clash", "sing-box", "singbox", "wintun", "wireguard", "tailscale", "vethernet", "virtualbox", "vmware", "tap-windows"} {
		if strings.Contains(name, term) {
			return true
		}
	}
	for _, word := range strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z')
	}) {
		if word == "meta" || word == "mihomo" || word == "tun" || word == "tap" {
			return true
		}
	}
	return false
}

func adapterAddresses(nic net.Interface) (Adapter, error) {
	item := Adapter{Name: nic.Name, Index: nic.Index, Addresses: []string{}, Gateways: []string{},
		MAC: nic.HardwareAddr.String(), MTU: nic.MTU, Up: nic.Flags&net.FlagUp != 0}
	addrs, err := nic.Addrs()
	for _, addr := range addrs {
		item.Addresses = append(item.Addresses, addr.String())
	}
	return item, err
}

func localAdapters() ([]Adapter, error) {
	nics, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	adapters := make([]Adapter, 0, len(nics))
	for _, nic := range nics {
		if nic.Flags&net.FlagUp != 0 && nic.Flags&net.FlagLoopback == 0 {
			item, _ := adapterAddresses(nic)
			adapters = append(adapters, item)
		}
	}
	// Addresses are still usable when Windows doesn't supply route or media metadata.
	_ = enrichInterfaces(adapters)
	return adapters, nil
}

func linkChoices(adapters []Adapter, preferred int, accepts func(netip.Addr) bool) []linkChoice {
	var choices []linkChoice
	for _, item := range adapters {
		if !item.Up {
			continue
		}
		physical := item.physical && !virtualAdapter(item.Name+" "+item.description)
		for _, raw := range item.Addresses {
			p, err := netip.ParsePrefix(raw)
			ip := p.Addr()
			if err != nil || !ip.Is4() || (!ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast()) ||
				(accepts != nil && !accepts(ip)) {
				continue
			}
			var gateway netip.Addr
			for _, address := range item.Gateways {
				g, err := netip.ParseAddr(address)
				if err != nil || !g.Is4() || !g.IsGlobalUnicast() || benchmarkIPv4.Contains(g) {
					continue
				}
				if !gateway.IsValid() || p.Contains(g) {
					gateway = g
				}
				if p.Contains(g) {
					break
				}
			}
			rank := 0
			switch {
			case benchmarkIPv4.Contains(ip):
				rank = 5
			case ip.IsLinkLocalUnicast():
				rank = 4
			case !physical:
				rank = 3
			case !gateway.IsValid():
				rank = 2
			case !p.Contains(gateway):
				rank = 1
			}
			if rank >= 4 {
				gateway = netip.Addr{}
			}
			choices = append(choices, linkChoice{item, p, gateway, rank})
		}
	}
	sort.SliceStable(choices, func(i, j int) bool {
		a, b := choices[i], choices[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if (a.adapter.Index == preferred) != (b.adapter.Index == preferred) {
			return a.adapter.Index == preferred
		}
		return a.adapter.Index < b.adapter.Index
	})
	if len(choices) > 0 && choices[0].rank < 3 {
		for i, c := range choices {
			if c.rank >= 3 {
				return choices[:i]
			}
		}
	}
	return choices
}

func (c linkChoice) link() Link {
	link := Link{Name: c.adapter.Name, Index: c.adapter.Index, Source: c.prefix.Addr().String(),
		DNS: c.adapter.DNS, Speed: c.adapter.LinkSpeedMbps, Wireless: c.adapter.Wireless}
	if c.gateway.IsValid() {
		link.Gateway = c.gateway.String()
	}
	return link
}

func preferredLink(adapters []Adapter) (linkChoice, error) {
	choices := linkChoices(adapters, bestInterface(), nil)
	if len(choices) == 0 {
		return linkChoice{}, errors.New("没有找到可用的本机 IPv4，请检查网线、Wi-Fi 或网卡设置")
	}
	return choices[0], nil
}

// DefaultLink provides the shared IPv4 choice without querying the WLAN driver.
func DefaultLink() (Link, error) {
	adapters, err := localAdapters()
	if err != nil {
		return Link{}, err
	}
	choice, err := preferredLink(adapters)
	if err != nil {
		return Link{}, err
	}
	return choice.link(), nil
}

// LocalIPv4 returns the same preferred addresses that the application uses for defaults.
func LocalIPv4(accepts func(netip.Addr) bool) []string {
	adapters, _ := localAdapters()
	out := []string{}
	seen := make(map[netip.Addr]bool)
	for _, choice := range linkChoices(adapters, bestInterface(), accepts) {
		ip := choice.prefix.Addr()
		if !seen[ip] {
			out = append(out, ip.String())
			seen[ip] = true
		}
	}
	return out
}
