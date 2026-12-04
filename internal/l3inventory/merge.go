// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"net"
	"net/netip"
	"slices"
	"strings"
)

func appendUnique(values []string, additions ...string) []string {
	for _, value := range additions {
		if value != "" && !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func hasAny(values []string, candidates ...string) bool {
	for _, value := range values {
		for _, candidate := range candidates {
			if strings.EqualFold(value, candidate) {
				return true
			}
		}
	}
	return false
}

func normalizedMAC(raw string) string {
	mac, err := net.ParseMAC(strings.TrimSpace(raw))
	if err != nil || len(mac) != 6 || mac[0]&1 != 0 || mac.String() == "00:00:00:00:00:00" {
		return ""
	}
	return mac.String()
}

func identityRank(d Device) int {
	switch {
	case hasAny(d.Evidence, "SADP", "DHIP", "ONVIF", "L3-ONVIF"):
		return 3
	case hasAny(d.Evidence, "L3-Favicon", "L3-TLS", "L2-TDP", "L2-MNDP", "L2-UBNT", "L2-Dahua"):
		return 2
	case hasAny(d.Evidence, "L3-SMB", "L3-NBNS"):
		return 1
	default:
		return 0
	}
}

func mergeDevice(rows []Device, d Device) []Device {
	d.MAC = normalizedMAC(d.MAC)
	baseline(&d)
	index, fallback, count := -1, -1, 0
	for i, old := range rows {
		if d.MAC != "" && d.MAC == old.MAC {
			index = i
			break
		}
		if d.IP != old.IP {
			continue
		}
		count++
		if d.MAC == "" || old.MAC == "" {
			fallback = i
		}
	}
	if index < 0 && count == 1 {
		index = fallback
	}
	if index < 0 {
		if d.MAC == "" && count > 1 {
			return rows
		}
		return append(rows, d)
	}
	old := rows[index]
	oldRank, newRank := identityRank(old), identityRank(d)
	if old.LinkIPv6 == "" {
		old.LinkIPv6 = d.LinkIPv6
	}
	if a, _ := netip.ParseAddr(old.IP); a.Is6() && a.IsLinkLocalUnicast() {
		if v4, _ := netip.ParseAddr(d.IP); v4.Is4() {
			old.IP = d.IP
			old.Segment = d.Segment
		}
	}
	if old.MAC == "" {
		old.MAC = d.MAC
	}
	if d.Model != "" && (old.Model == "" || newRank > oldRank) {
		old.Model = d.Model
	}
	if d.Serial != "" && (old.Serial == "" || newRank > oldRank) {
		old.Serial = d.Serial
	}
	if d.Name != "" && (old.Name == "" || newRank > oldRank) {
		old.Name = d.Name
	}
	if d.Vendor != "" && (old.Vendor == "" || strings.HasPrefix(old.Vendor, "未知") || newRank > oldRank) {
		old.Vendor = d.Vendor
	}
	if d.Kind != "" && (old.Kind == "" || newRank > oldRank) {
		old.Kind = d.Kind
	}
	if old.Segment == "" {
		old.Segment = d.Segment
	}
	if d.Interface != "" && (old.Interface == "" || hasAny(d.Evidence, "L3-SNMP")) {
		old.Interface = d.Interface
	}
	if d.Port != "" && (old.Port == "" || hasAny(d.Evidence, "L3-SNMP")) {
		old.Port = d.Port
	}
	if old.VLAN == "" {
		old.VLAN = d.VLAN
	}
	if old.Activation == "" {
		old.Activation = d.Activation
	}
	if old.RTT == 0 || (d.RTT > 0 && d.RTT < old.RTT) {
		old.RTT = d.RTT
	}
	if old.TLS == nil {
		old.TLS = d.TLS
	}
	if old.SMB == nil {
		old.SMB = d.SMB
	}
	old.Evidence = appendUnique(slices.Clone(old.Evidence), d.Evidence...)
	old.Badges = appendUnique(slices.Clone(old.Badges), d.Badges...)
	old.URLs = appendUnique(slices.Clone(old.URLs), d.URLs...)
	old.Services = appendUnique(slices.Clone(old.Services), d.Services...)
	old.Open = append(slices.Clone(old.Open), d.Open...)
	slices.Sort(old.Open)
	old.Open = slices.Compact(old.Open)
	rows[index] = old
	return rows
}
