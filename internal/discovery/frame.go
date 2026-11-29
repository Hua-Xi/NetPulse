package discovery

import (
	"bytes"
	"encoding/binary"
	"net"
)

func Frame(b []byte) (Device, bool) {
	var d Device
	if len(b) < 14 {
		return d, false
	}
	src := net.HardwareAddr(b[6:12]).String()
	d.MAC = mac(src)
	dest := b[:6]
	typ := binary.BigEndian.Uint16(b[12:14])
	p := b[14:]
	for i := 0; i < 2 && (typ == 0x8100 || typ == 0x88a8); i++ {
		if len(p) < 4 {
			return d, false
		}
		typ = binary.BigEndian.Uint16(p[2:4])
		p = p[4:]
	}
	switch {
	case typ == 0x0806:
		if len(p) < 28 || binary.BigEndian.Uint16(p[:2]) != 1 || binary.BigEndian.Uint16(p[2:4]) != 0x0800 || p[4] != 6 || p[5] != 4 || !(p[7] == 1 || p[7] == 2) || p[6] != 0 {
			return d, false
		}
		d.IP = address(net.IP(p[14:18]).String())
		d.MAC = mac(net.HardwareAddr(p[8:14]).String())
		d.Protocols = []string{"ARP"}
		return d, d.IP != "" && d.MAC != ""
	case typ == 0x88cc:
		d.Protocols = []string{"LLDP"}
		for len(p) >= 2 {
			h := binary.BigEndian.Uint16(p)
			kind, n := h>>9, int(h&511)
			if len(p) < 2+n {
				return d, false
			}
			v := p[2 : 2+n]
			p = p[2+n:]
			if kind == 0 {
				break
			}
			switch kind {
			case 2:
				if len(v) > 1 {
					if v[0] == 3 && len(v) == 7 {
						d.Port = net.HardwareAddr(v[1:]).String()
					} else {
						d.Port = textField(string(v[1:]))
					}
				}
			case 5:
				d.Model = textField(string(v))
			case 8:
				if len(v) >= 6 && v[0] == 5 && v[1] == 1 {
					d.IP = address(net.IP(v[2:6]).String())
				}
			}
		}
		return d, d.MAC != "" && (d.Model != "" || d.Port != "")
	case typ <= 1500 && len(p) >= 12 && bytes.Equal(p[:8], []byte{170, 170, 3, 0, 0, 12, 32, 0}):
		d.Protocols = []string{"CDP"}
		p = p[12:]
		for len(p) >= 4 {
			k, n := binary.BigEndian.Uint16(p), int(binary.BigEndian.Uint16(p[2:]))
			if n < 4 || n > len(p) {
				return d, false
			}
			v := p[4:n]
			p = p[n:]
			switch k {
			case 1:
				if d.Model == "" {
					d.Model = textField(string(v))
				}
			case 3:
				d.Port = textField(string(v))
			case 6:
				d.Model = textField(string(v))
			case 2:
				if len(v) >= 13 && v[4] == 1 && v[5] == 1 && v[6] == 0xcc && binary.BigEndian.Uint16(v[7:9]) == 4 {
					d.IP = address(net.IP(v[9:13]).String())
				}
			}
		}
		return d, d.MAC != "" && (d.Model != "" || d.Port != "")
	case typ == 0x0800 && bytes.Equal(dest, []byte{255, 255, 255, 255, 255, 255}):
		if len(p) < 20 || p[0]>>4 != 4 {
			return d, false
		}
		d.IP = address(net.IP(p[12:16]).String())
		d.Protocols = []string{"IPv4 广播"}
		return d, d.IP != ""
	}
	return d, false
}
