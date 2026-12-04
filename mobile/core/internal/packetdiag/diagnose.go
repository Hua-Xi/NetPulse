// SPDX-License-Identifier: GPL-3.0-only
// Package packetdiag summarizes captured Ethernet frames without sending packets.
package packetdiag

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"strings"
	"time"
	"unicode"
)

type Neighbor struct {
	Protocol        string `json:"protocol"`
	MAC             string `json:"mac"`
	Name            string `json:"name,omitempty"`
	Model           string `json:"model,omitempty"`
	Port            string `json:"port,omitempty"`
	PortDescription string `json:"portDescription,omitempty"`
	Management      string `json:"management,omitempty"`
	VLAN            int    `json:"vlan,omitempty"`
}
type Device struct {
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Vendor string `json:"vendor,omitempty"`
}
type Finding struct {
	Kind    string   `json:"kind"`
	Title   string   `json:"title"`
	Target  string   `json:"target,omitempty"`
	Detail  string   `json:"detail,omitempty"`
	Count   int      `json:"count,omitempty"`
	Devices []Device `json:"devices,omitempty"`
}
type Report struct {
	Routing   []RoutingHint `json:"routing,omitempty"`
	Frames    int           `json:"frames"`
	Neighbors []Neighbor    `json:"neighbors"`
	Findings  []Finding     `json:"findings"`
	Brief     string        `json:"brief"`
	Redacted  string        `json:"redacted"`
}

var be = binary.BigEndian

type ethernet struct {
	mac   string
	vlan  uint16
	typ   uint16
	group bool
	data  []byte
}

func decodeEthernet(frame []byte) ethernet {
	if len(frame) < 14 {
		return ethernet{}
	}
	f := ethernet{mac: validMAC(frame[6:12]), typ: be.Uint16(frame[12:]), group: frame[0]&1 != 0, data: frame[14:]}
	for depth := 0; f.typ == 0x8100 || f.typ == 0x88a8 || f.typ == 0x9100; depth++ {
		if depth == 2 || len(f.data) < 4 {
			return ethernet{}
		}
		f.vlan = be.Uint16(f.data) & 4095
		f.typ = be.Uint16(f.data[2:])
		f.data = f.data[4:]
	}
	return f
}
func validMAC(b []byte) string {
	if len(b) != 6 || b[0]&1 != 0 || bytes.Equal(b, []byte{0, 0, 0, 0, 0, 0}) {
		return ""
	}
	return net.HardwareAddr(b).String()
}
func label(raw []byte) string {
	runes := []rune(strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, string(raw))))
	return string(runes[:min(len(runes), 96)])
}
func decodeNeighbor(frame []byte, f ethernet) (Neighbor, bool) {
	switch {
	case f.typ == 0x88cc:
		return lldp(f)
	case f.typ >= 12 && f.typ <= 1500 && len(f.data) >= 8 && bytes.Equal(frame[:6], []byte{1, 0, 12, 204, 204, 204}) &&
		bytes.Equal(f.data[:8], []byte{0xaa, 0xaa, 3, 0, 0, 12, 0x20, 0}):
		if int(f.typ) > len(f.data) {
			return Neighbor{}, false
		}
		f.data = f.data[8:f.typ]
		return cdp(f)
	}
	return Neighbor{}, false
}
func lldp(f ethernet) (Neighbor, bool) {
	n := Neighbor{MAC: f.mac, Protocol: "LLDP"}
	var chassis bool
	p := f.data
	for len(p) >= 2 {
		h := be.Uint16(p)
		t, size := h>>9, int(h&511)
		if size > len(p)-2 {
			return Neighbor{}, false
		}
		v := p[2 : 2+size]
		p = p[2+size:]
		switch t {
		case 0:
			return n, size == 0 && chassis && n.Port != "" && n.MAC != ""
		case 1:
			chassis = len(v) > 1
		case 2:
			if len(v) == 7 && v[0] == 3 {
				n.Port = net.HardwareAddr(v[1:]).String()
			} else if len(v) > 1 {
				n.Port = label(v[1:])
			}
		case 4:
			n.PortDescription = label(v)
		case 5:
			n.Name = label(v)
		case 6:
			n.Model = label(v)
		case 8:
			if len(v) >= 2 && (v[0] == 5 && v[1] == 1 || v[0] == 17 && v[1] == 2) && 1+int(v[0]) <= len(v) {
				if ip, ok := netip.AddrFromSlice(v[2 : 1+int(v[0])]); ok {
					n.Management = ip.String()
				}
			}
		case 127:
			if len(v) == 6 && bytes.Equal(v[:4], []byte{0, 0x80, 0xc2, 1}) {
				n.VLAN = int(be.Uint16(v[4:]) & 4095)
			}
		}
	}
	return Neighbor{}, false
}
func cdp(f ethernet) (Neighbor, bool) {
	n := Neighbor{MAC: f.mac, Protocol: "CDP"}
	if len(f.data) < 4 || (f.data[0] != 1 && f.data[0] != 2) {
		return n, false
	}
	for p := f.data[4:]; len(p) > 0; {
		if len(p) < 4 {
			return Neighbor{}, false
		}
		t, size := be.Uint16(p), int(be.Uint16(p[2:]))
		if size < 4 || size > len(p) {
			return Neighbor{}, false
		}
		v := p[4:size]
		p = p[size:]
		switch t {
		case 1:
			n.Name = label(v)
		case 2, 22:
			if addr := cdpAddress(v); addr != "" {
				n.Management = addr
			}
		case 3:
			n.Port = label(v)
		case 6:
			n.Model = label(v)
		case 10:
			if len(v) == 2 {
				n.VLAN = int(be.Uint16(v) & 4095)
			}
		}
	}
	return n, n.Port != "" && n.Name != "" && n.MAC != ""
}
func cdpAddress(raw []byte) string {
	if len(raw) < 4 {
		return ""
	}
	count := be.Uint32(raw)
	for p, i := raw[4:], uint32(0); i < min(count, 16) && len(p) >= 4; i++ {
		protoSize := int(p[1])
		if protoSize > len(p)-4 {
			return ""
		}
		kind := p[0]
		proto := p[2 : 2+protoSize]
		p = p[2+protoSize:]
		size := int(be.Uint16(p))
		p = p[2:]
		if size > len(p) {
			return ""
		}
		if (kind == 1 && bytes.Equal(proto, []byte{0xcc}) && size == 4) ||
			(kind == 2 && len(proto) >= 2 && be.Uint16(proto[len(proto)-2:]) == 0x86dd && size == 16) {
			if ip, ok := netip.AddrFromSlice(p[:size]); ok {
				return ip.String()
			}
		}
		p = p[size:]
	}
	return ""
}

type packet struct {
	src, dst netip.Addr
	protocol byte
	sp, dp   uint16
	vlan     uint16
	flags    byte
	seq, ack uint32
	data     []byte
}

func decodePacket(f ethernet) (p packet) {
	p.vlan = f.vlan
	b := f.data
	switch f.typ {
	case 0x800:
		if len(b) < 20 || b[0]>>4 != 4 || be.Uint16(b[6:])&0x3fff != 0 {
			return
		}
		h, end := int(b[0]&15)*4, int(be.Uint16(b[2:]))
		if h < 20 || h > len(b) || end < h {
			return
		}
		p.src, _ = netip.AddrFromSlice(b[12:16])
		p.dst, _ = netip.AddrFromSlice(b[16:20])
		p.protocol = b[9]
		b = b[h:min(end, len(b))]
	case 0x86dd:
		if len(b) < 40 || b[0]>>4 != 6 {
			return
		}
		p.src, _ = netip.AddrFromSlice(b[8:24])
		p.dst, _ = netip.AddrFromSlice(b[24:40])
		p.protocol = b[6]
		b = b[40:min(40+int(be.Uint16(b[4:])), len(b))]
		for depth := 0; depth < 8 && (p.protocol == 0 || p.protocol == 43 || p.protocol == 60); depth++ {
			if len(b) < 2 || (int(b[1])+1)*8 > len(b) {
				p.protocol = 0
				return
			}
			p.protocol, b = b[0], b[(int(b[1])+1)*8:]
		}
	}
	if (p.protocol != 6 && p.protocol != 17) || len(b) < 8 {
		p.protocol = 0
		return
	}
	p.sp, p.dp = be.Uint16(b), be.Uint16(b[2:])
	if p.protocol == 6 {
		if len(b) < 20 {
			p.protocol = 0
			return
		}
		h := int(b[12]>>4) * 4
		if h < 20 || h > len(b) {
			p.protocol = 0
			return
		}
		p.seq, p.ack, p.flags = be.Uint32(b[4:]), be.Uint32(b[8:]), b[13]
		p.data = b[h:]
	} else {
		end := int(be.Uint16(b[4:]))
		if end < 8 || end > len(b) {
			p.protocol = 0
			return
		}
		p.data = b[8:end]
	}
	return
}

type flow struct {
	a, b netip.AddrPort
	vlan uint16
}

func (p packet) route() flow {
	return flow{netip.AddrPortFrom(p.src, p.sp), netip.AddrPortFrom(p.dst, p.dp), p.vlan}
}
func (f flow) reverse() flow { return flow{f.b, f.a, f.vlan} }

type timed struct {
	at    time.Time
	label string
}
type syn struct {
	at       time.Time
	sequence uint32
}
type sequence struct {
	seen []uint32
	at   time.Time
}
type dnsKey struct {
	route flow
	id    uint16
	proto byte
	name  string
}
type arpKey struct {
	ip   string
	vlan uint16
}
type dhcpKey struct {
	vlan  uint16
	relay string
}
type Analyzer struct {
	prefixes  []netip.Prefix
	lookup    func(string) string
	frames    int
	neighbors map[string]Neighbor
	routing   map[string]RoutingHint
	ghost     map[Device]bool
	arp       map[arpKey]map[string]Device
	dhcp      map[dhcpKey]map[string]Device
	syns      map[flow]syn
	sequence  map[flow]sequence
	dns       map[dnsKey]time.Time
	camera    map[string]timed
	findings  map[[3]string]Finding
}

func New(prefixes []netip.Prefix, lookup func(string) string) *Analyzer {
	return &Analyzer{prefixes: prefixes, lookup: lookup, neighbors: make(map[string]Neighbor), routing: make(map[string]RoutingHint), ghost: make(map[Device]bool),
		arp: make(map[arpKey]map[string]Device), dhcp: make(map[dhcpKey]map[string]Device), syns: make(map[flow]syn),
		sequence: make(map[flow]sequence), dns: make(map[dnsKey]time.Time), camera: make(map[string]timed), findings: make(map[[3]string]Finding)}
}
func (a *Analyzer) device(ip, mac string) Device {
	d := Device{IP: ip, MAC: mac}
	if mac != "" && a.lookup != nil {
		d.Vendor = a.lookup(mac)
	}
	return d
}
func (a *Analyzer) count(kind, title, target, detail string) {
	key := [3]string{kind, target, detail}
	v, ok := a.findings[key]
	if !ok && len(a.findings) >= 512 {
		return
	}
	v.Kind, v.Title, v.Target, v.Detail = kind, title, target, detail
	v.Count++
	a.findings[key] = v
}
func (a *Analyzer) ghostSource(ip netip.Addr, mac string) {
	if !ip.Is4() || !ip.IsGlobalUnicast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) || mac == "" || len(a.prefixes) == 0 || len(a.ghost) >= 128 {
		return
	}
	for _, prefix := range a.prefixes {
		if prefix.Contains(ip) {
			return
		}
	}
	a.ghost[a.device(ip.String(), mac)] = true
}
func (a *Analyzer) Observe(raw []byte, at time.Time) {
	if len(raw) < 14 {
		return
	}
	a.frames++
	f := decodeEthernet(raw)
	if n, ok := decodeNeighbor(raw, f); ok {
		key := n.Protocol + "/" + n.MAC + "/" + n.Port
		if _, exists := a.neighbors[key]; exists || len(a.neighbors) < 64 {
			a.neighbors[key] = n
		}
		return
	}
	if f.typ == 0x806 {
		d := f.data
		if len(d) < 28 || be.Uint16(d) != 1 || be.Uint16(d[2:]) != 0x800 || d[4] != 6 || d[5] != 4 {
			return
		}
		op := be.Uint16(d[6:])
		mac := validMAC(d[8:14])
		ip, _ := netip.AddrFromSlice(d[14:18])
		if (op != 1 && op != 2) || mac == "" || mac != f.mac || !ip.IsGlobalUnicast() || ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
			return
		}
		if f.group {
			a.ghostSource(ip, mac)
		}
		// Standard answers and gratuitous announcements constitute claims.
		if op == 2 || bytes.Equal(d[14:18], d[24:28]) {
			k := arpKey{ip.String(), f.vlan}
			if a.arp[k] == nil && len(a.arp) < 1024 {
				a.arp[k] = make(map[string]Device)
			}
			if m := a.arp[k]; m != nil && len(m) < 12 {
				m[mac] = a.device(k.ip, mac)
			}
		}
		return
	}
	for _, hint := range routing(f) {
		key := hint.key()
		if _, exists := a.routing[key]; exists || len(a.routing) < 96 {
			a.routing[key] = hint
		}
	}
	p := decodePacket(f)
	if p.protocol == 0 {
		return
	}
	if f.group && p.protocol == 17 && (p.sp == 5353 || p.dp == 5353 || p.sp == 67 || p.sp == 68) {
		a.ghostSource(p.src, f.mac)
	}
	if p.protocol == 6 {
		a.tcp(p, at)
	}
	if p.sp == 53 || p.dp == 53 {
		a.observeDNS(p, at)
	}
	if p.protocol == 17 {
		if p.sp == 67 && (p.dp == 68 || p.dp == 67) {
			a.observeDHCP(p, f.mac)
		}
		if p.sp == 37020 || p.dp == 37020 || p.sp == 3702 || p.dp == 3702 {
			a.observeCamera(p, at)
		}
	}
}
func (a *Analyzer) tcp(p packet, at time.Time) {
	f := p.route()
	const fin, rst, synFlag, ack = 1, 4, 2, 16
	if p.flags&rst != 0 {
		target := f.a
		if _, pending := a.syns[f]; pending {
			target = f.b
		}
		a.count("tcp-reset", "TCP 连接被重置", target.String(), "看到 TCP RST，可能是目标拒绝连接或中途断开。")
		delete(a.syns, f)
		delete(a.syns, f.reverse())
		delete(a.sequence, f)
		delete(a.sequence, f.reverse())
		return
	}
	if p.flags&synFlag != 0 && p.flags&ack == 0 {
		if cached, ok := a.syns[f]; ok && cached.sequence == p.seq && at.Sub(cached.at) < time.Minute {
			a.count("tcp-retransmit", "疑似 TCP 重传", f.b.String(), "重复出现同一 SYN 或数据序列，请核对链路丢包。")
		} else if ok || len(a.syns) < 2048 {
			a.syns[f] = syn{at, p.seq}
		}
		delete(a.sequence, f)
		delete(a.sequence, f.reverse())
		return
	}
	if p.flags&(synFlag|ack) == (synFlag | ack) {
		if pending, ok := a.syns[f.reverse()]; ok && p.ack == pending.sequence+1 {
			delete(a.syns, f.reverse())
		}
	}
	if p.flags&fin != 0 {
		delete(a.sequence, f)
		delete(a.sequence, f.reverse())
		return
	}
	if len(p.data) == 0 {
		return
	}
	v, seen := a.sequence[f]
	if seen && at.Sub(v.at) > time.Minute {
		v = sequence{}
		seen = false
	}
	if seen {
		for _, seq := range v.seen {
			if seq == p.seq {
				a.count("tcp-retransmit", "疑似 TCP 重传", f.b.String(), "重复出现同一 SYN 或数据序列，请核对链路丢包。")
				break
			}
		}
	}
	if seen || len(a.sequence) < 2048 {
		v.at = at
		if len(v.seen) >= 12 {
			v.seen = v.seen[1:]
		}
		v.seen = append(v.seen, p.seq)
		a.sequence[f] = v
	}
}
