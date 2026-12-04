// SPDX-License-Identifier: GPL-3.0-only
package packetdiag

import (
	"fmt"
	"net"
	"net/netip"
)

type RoutingHint struct {
	Protocol  string `json:"protocol"`
	Source    string `json:"source"`
	Group     *int   `json:"group,omitempty"`
	Priority  *int   `json:"priority,omitempty"`
	State     string `json:"state,omitempty"`
	VirtualIP string `json:"virtualIP,omitempty"`
	RouterID  string `json:"routerID,omitempty"`
	Network   string `json:"network,omitempty"`
	VLAN      uint16 `json:"vlan,omitempty"`
}

func routing(f ethernet) []RoutingHint {
	b := f.data
	if f.typ != 0x800 || len(b) < 20 || b[0]>>4 != 4 || be.Uint16(b[6:])&0x3fff != 0 {
		return nil
	}
	h, size := int(b[0]&15)*4, int(be.Uint16(b[2:4]))
	if h < 20 || size < h || size > len(b) {
		return nil
	}
	ip, _ := netip.AddrFromSlice(b[12:16])
	if !ip.IsGlobalUnicast() && !ip.IsLinkLocalUnicast() {
		return nil
	}
	dst := [4]byte(b[16:20])
	p := b[h:size]
	base := RoutingHint{Source: ip.String(), VLAN: f.vlan}
	switch {
	case b[9] == 112 && dst == [4]byte{224, 0, 0, 18}:
		if len(p) < 8 || (p[0] != 0x21 && p[0] != 0x31) || p[1] == 0 || p[3] == 0 || 8+4*int(p[3]) > len(p) {
			return nil
		}
		base.Protocol = "VRRP"
		group, priority := int(p[1]), int(p[2])
		base.Group, base.Priority = &group, &priority
		var out []RoutingHint
		for i := range min(16, int(p[3])) {
			vip, _ := netip.AddrFromSlice(p[8+i*4 : 12+i*4])
			if vip.IsGlobalUnicast() || vip.IsLinkLocalUnicast() {
				row := base
				row.VirtualIP = vip.String()
				out = append(out, row)
			}
		}
		return out
	case b[9] == 17 && (dst == [4]byte{224, 0, 0, 2} || dst == [4]byte{224, 0, 0, 102}):
		if len(p) < 8 || be.Uint16(p[2:4]) != 1985 {
			return nil
		}
		n := int(be.Uint16(p[4:6]))
		if n < 8 || n > len(p) {
			return nil
		}
		return hsrpHint(p[8:n], dst[3] == 102, base)
	case b[9] == 89 && dst == [4]byte{224, 0, 0, 5}:
		if len(p) < 44 || p[0] != 2 || p[1] != 1 || be.Uint16(p[2:4]) < 44 || int(be.Uint16(p[2:4])) > len(p) {
			return nil
		}
		ones, bits := net.IPMask(p[24:28]).Size()
		id, _ := netip.AddrFromSlice(p[4:8])
		base.Protocol, base.RouterID = "OSPF Hello", id.String()
		if bits == 32 && ones > 0 {
			base.Network = netip.PrefixFrom(ip, ones).Masked().String()
		}
		return []RoutingHint{base}
	}
	return nil
}

func hsrpHint(p []byte, v2 bool, hint RoutingHint) []RoutingHint {
	var group, state, priority int
	var raw []byte
	states := map[int]string{0: "初始", 1: "学习", 2: "监听", 4: "通告", 8: "备用", 16: "活动"}
	if v2 {
		for len(p) >= 2 && p[0] != 1 {
			size := 2 + int(p[1])
			if size > len(p) {
				return nil
			}
			p = p[size:]
		}
		if len(p) < 42 || p[1] != 40 || p[2] != 2 || p[3] != 0 || p[5] != 4 {
			return nil
		}
		group, state, priority = int(be.Uint16(p[6:8])), int(p[4]), int(be.Uint32(p[14:18]))
		raw = p[26:30]
		states = map[int]string{0: "禁用", 1: "初始", 2: "学习", 3: "监听", 4: "通告", 5: "备用", 6: "活动"}
		if group > 4095 || priority < 0 || priority > 255 {
			return nil
		}
	} else {
		if len(p) < 20 || p[0] != 0 || p[1] != 0 {
			return nil
		}
		group, state, priority = int(p[6]), int(p[2]), int(p[5])
		raw = p[16:20]
	}
	vip, _ := netip.AddrFromSlice(raw)
	if !vip.IsGlobalUnicast() && !vip.IsLinkLocalUnicast() {
		return nil
	}
	hint.Protocol, hint.VirtualIP = "HSRP", vip.String()
	hint.Group, hint.Priority, hint.State = &group, &priority, states[state]
	if hint.State == "" {
		hint.State = fmt.Sprintf("状态 %d", state)
	}
	return []RoutingHint{hint}
}

func (h RoutingHint) key() string {
	group := -1
	if h.Group != nil {
		group = *h.Group
	}
	return fmt.Sprintf("%s/%s/%s/%s/%s/%d/%d", h.Protocol, h.Source, h.VirtualIP, h.RouterID, h.Network, group, h.VLAN)
}
