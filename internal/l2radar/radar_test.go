package l2radar

import (
	"bytes"
	"net"
	"strings"
	"testing"
	"time"
)

func TestDiscoverAndOffers(t *testing.T) {
	mac, _ := net.ParseMAC("74:39:89:22:9d:44")
	f := discoverFrame(mac, 123)
	if !bytes.Equal(f[:6], broadcastMAC) || !bytes.Equal(f[6:12], mac) || be.Uint16(f[34:]) != 68 || f[42] != 1 || f[284] != 1 {
		t.Fatal("incorrect DHCP Discover")
	}
	var sum uint32
	for i := 14; i < 34; i += 2 {
		sum += uint32(be.Uint16(f[i:]))
	}
	for sum>>16 != 0 {
		sum = sum&65535 + sum>>16
	}
	if sum != 65535 {
		t.Fatal("bad IPv4 checksum")
	}
	a := newAnalyzer(mac, 123)
	be.PutUint16(f[34:], 67)
	be.PutUint16(f[36:], 68)
	p := f[42:]
	p[0] = 2
	copy(p[16:20], []byte{192, 0, 2, 50})
	copy(p[24:28], []byte{192, 0, 2, 3})
	opts := []byte{53, 1, 2, 54, 4, 192, 0, 2, 1, 1, 4, 255, 255, 255, 0, 3, 4, 192, 0, 2, 1, 255}
	copy(p[240:], opts)
	be.PutUint32(p[4:], 124)
	a.observe(f, time.Now())
	if len(a.Offers) != 0 {
		t.Fatal("unrelated offer")
	}
	be.PutUint32(p[4:], 123)
	a.observe(f, time.Now())
	a.observe(f, time.Now())
	p[248] = 2
	a.observe(f, time.Now())
	r := a.finish(time.Second)
	if len(r.Offers) != 2 || r.Offers[0].Subnet != "192.0.2.0/24" || r.Offers[0].Gateway != "192.0.2.1" || r.Offers[0].Relay != "192.0.2.3" || !strings.Contains(strings.Join(r.Alerts, " "), "多 DHCP") {
		t.Fatal(r)
	}
	for i := 0; i < len(f); i++ {
		a.observe(f[:i], time.Now())
	}
}
func TestStormRootAndVideo(t *testing.T) {
	mac, _ := net.ParseMAC("74:39:89:22:9d:44")
	a := newAnalyzer(mac, 0)
	t0 := time.Now()
	f := make([]byte, 42)
	copy(f, broadcastMAC)
	copy(f[6:], mac)
	be.PutUint16(f[12:], 0x806)
	be.PutUint16(f[20:], 1)
	for i := 0; i < 1100; i++ {
		a.observe(f, t0)
	}
	bp := make([]byte, 52)
	copy(bp, []byte{1, 128, 194, 0, 0, 0})
	be.PutUint16(bp[12:], 38)
	copy(bp[14:], []byte{66, 66, 3, 0, 0, 2, 2, 1})
	copy(bp[24:], mac)
	copy(bp[36:], mac)
	a.observe(bp, t0)
	bp[29]++
	a.observe(bp, t0)
	f = make([]byte, 1500)
	f[0] = 2
	f[6] = 4
	be.PutUint16(f[12:], 0x800)
	f[14] = 0x45
	be.PutUint16(f[16:], 1486)
	f[23] = 6
	be.PutUint16(f[34:], 554)
	for i := 0; i < 500; i++ {
		a.observe(f, t0)
	}
	r := a.finish(time.Second)
	if r.ARPPPS != 1100 || len(r.Bridges) != 2 || !strings.Contains(r.Bridges[1].Event, "根桥") || r.VideoMbps != 6 || r.DuplicatePPS < 1099 || r.Top[0].Vendor == "" || len(r.Alerts) < 3 {
		t.Fatal(r)
	}
}
