package rootprobe

import (
	"bytes"
	"net"
	oui "netpulse.mobile/internal/oui"
)

var broadcastMAC = []byte{255, 255, 255, 255, 255, 255}
var cookie = []byte{99, 130, 83, 99}

// The fixed Discover uses the interface's own MAC. No REQUEST or lease change follows.
func discoverFrame(mac net.HardwareAddr, id uint32) []byte {
	f := make([]byte, 14+20+8+300)
	copy(f, broadcastMAC)
	copy(f[6:], mac)
	be.PutUint16(f[12:], 0x800)
	ip := f[14:]
	ip[0] = 0x45
	be.PutUint16(ip[2:], uint16(len(ip)))
	ip[8] = 64
	ip[9] = 17
	copy(ip[16:20], broadcastMAC[:4])
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(be.Uint16(ip[i:]))
	}
	for sum>>16 != 0 {
		sum = sum&65535 + sum>>16
	}
	be.PutUint16(ip[10:], ^uint16(sum))
	u := ip[20:]
	be.PutUint16(u, 68)
	be.PutUint16(u[2:], 67)
	be.PutUint16(u[4:], uint16(len(u)))
	p := u[8:]
	p[0] = 1
	p[1] = 1
	p[2] = 6
	be.PutUint32(p[4:], id)
	p[10] = 128
	copy(p[28:34], mac)
	copy(p[236:], cookie)
	copy(p[240:], []byte{53, 1, 1, 55, 3, 1, 3, 54, 255})
	return f
}
func (a *analyzer) offer(p []byte, mac, ip string) {
	if len(p) < 244 || p[0] != 2 || p[1] != 1 || p[2] != 6 || !bytes.Equal(p[236:240], cookie) {
		return
	}
	if a.xid != 0 && (be.Uint32(p[4:]) != a.xid || !bytes.Equal(p[28:34], a.local)) {
		return
	}
	o := Offer{Server: ip, MAC: mac, Vendor: oui.LookupOUI(mac), Address: net.IP(p[16:20]).String()}
	if !net.IP(p[24:28]).IsUnspecified() {
		o.Relay = net.IP(p[24:28]).String()
	}
	offered := false
	for i := 240; i < len(p); {
		k := p[i]
		i++
		if k == 255 {
			break
		}
		if k == 0 {
			continue
		}
		if i >= len(p) {
			return
		}
		n := int(p[i])
		i++
		if i+n > len(p) {
			return
		}
		v := p[i : i+n]
		i += n
		switch k {
		case 53:
			offered = n == 1 && v[0] == 2
		case 54:
			if n == 4 {
				o.Server = net.IP(v).String()
			}
		case 1:
			if n == 4 {
				ones, bits := net.IPMask(v).Size()
				if bits == 32 {
					o.Subnet = (&net.IPNet{IP: net.IP(p[16:20]).Mask(net.CIDRMask(ones, 32)), Mask: net.CIDRMask(ones, 32)}).String()
				}
			}
		case 3:
			if n >= 4 {
				o.Gateway = net.IP(v[:4]).String()
			}
		}
	}
	if !offered {
		return
	}
	for i, old := range a.Offers {
		if old.Server != o.Server {
			continue
		}
		if old.MAC == o.MAC || o.Relay != "" {
			return
		}
		if old.Relay != "" {
			a.Offers[i] = o
			return
		}
	}
	if len(a.Offers) < 256 {
		a.Offers = append(a.Offers, o)
	}
}
