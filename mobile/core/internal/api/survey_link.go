package api

import (
	"errors"
	"net"
	"net/netip"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/topology"
)

// An old scan caller with no interface selection still uses the system route.
func surveyLink(links network.Links, mode, adapter, ip string) (network.Interface, error) {
	if mode == "scan" && adapter == "" && ip == "" {
		return network.Interface{}, nil
	}
	for _, a := range links.Interfaces {
		addr, err := netip.ParseAddr(a.IP)
		if err != nil || !addr.Is4() || addr.IsUnspecified() || addr.IsLoopback() || addr.IsMulticast() || a.Name == "" ||
			(adapter != "" && a.Name != adapter) || (ip != "" && a.IP != ip) || a.Transport == "vpn" || a.Transport == "cellular" {
			continue
		}
		if mode == "discover" && a.Index == 0 {
			nic, err := net.InterfaceByName(a.Name)
			if err != nil || nic.Index <= 0 {
				return network.Interface{}, errors.New("无法确认所选网卡，请重新读取网卡后再发现设备")
			}
			a.Index = nic.Index
		}
		// On overlapping links a source address alone cannot select the egress.
		if mode == "scan" {
			for _, other := range links.Interfaces {
				if other.Name != a.Name && other.IP == a.IP {
					return network.Interface{}, errors.New("两块网卡使用相同的本机 IPv4，请断开其中一条连接再扫网段")
				}
			}
		}
		return a, nil
	}
	return network.Interface{}, errors.New("所选网卡未取得可用的局域网 IPv4，请检查 Wi-Fi 或网线并重新读取网卡")
}

func surveyNetworkKey(links network.Links, link network.Interface) string {
	if link.Name != "" {
		links = network.Links{Interfaces: []network.Interface{link}}
	}
	return topology.NetworkKey(links)
}

func scopedKnownIPs(p site.Package, key string) []string {
	if key == "" {
		return nil
	}
	var scoped site.Package
	for _, s := range p.Scans {
		if s.NetworkKey == key {
			scoped.Scans = append(scoped.Scans, s)
		}
	}
	for _, a := range p.Assets {
		if a.NetworkKey == key {
			scoped.Assets = append(scoped.Assets, a)
		}
	}
	return knownScanIPs(scoped)
}

func surveyChanges(scans []site.Scan, report network.Report, mode, key string) *network.ScanChanges {
	if key == "" || !report.Completed || report.Adapter == "" {
		return nil
	}
	source := "网段扫描"
	if mode == "discover" {
		source = "设备发现"
	}
	for i := len(scans) - 1; i >= 0; i-- {
		s := scans[i]
		if !s.Complete || s.NetworkKey != key || s.Source != source || s.Scope != report.Scope || s.Adapter != report.Adapter || s.LocalIP != report.IP {
			continue
		}
		var before, after []observedID
		for _, d := range s.Devices {
			if d.State != "up" && d.State != "online" {
				continue
			}
			v := observedID{IP: d.IP}
			// Historic subnet pings carried ARP hints only. Full discovery
			// snapshots can supply an observed hardware identity.
			if mode == "discover" {
				v.MAC = site.UnicastMAC(d.MAC)
			}
			before = append(before, v)
		}
		for _, d := range report.Devices {
			if d.State == "online" {
				after = append(after, observedIdentity(d))
			}
		}
		countNew := func(prior, now []observedID) int {
			count := 0
			for _, label := range arrivalLabels(prior, nil, now) {
				if label == "刚接入" {
					count++
				}
			}
			return count
		}
		changes := network.ScanChanges{Added: countNew(before, after), Missing: countNew(after, before)}
		return &changes
	}
	return nil
}
