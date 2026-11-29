package capture

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
)

func ipFrame(proto byte, l4 []byte) []byte {
	b := make([]byte, 34+len(l4))
	be.PutUint16(b[12:], 0x800)
	b[14] = 0x45
	be.PutUint16(b[16:], uint16(20+len(l4)))
	b[23] = proto
	copy(b[26:30], []byte{192, 0, 2, 1})
	copy(b[30:34], []byte{192, 0, 2, 2})
	copy(b[34:], l4)
	return b
}
func TestAnomalies(t *testing.T) {
	c, e := newCollector(Config{Interface: 7})
	if e != nil {
		t.Fatal(e)
	}
	add := func(b []byte, want string) {
		t.Helper()
		c.add(b, len(b), time.Now())
		p := c.report.Packets[len(c.report.Packets)-1]
		if p.Issue != want || (want != "" && p.Explanation == "") {
			t.Fatal(p, want)
		}
	}
	tcp := make([]byte, 21)
	tcp[12] = 5 << 4
	be.PutUint16(tcp, 8000)
	tcp[13] = 4
	add(ipFrame(6, tcp), "rst")
	tcp[13] = 16
	add(ipFrame(6, tcp), "seq_overlap")
	udp := make([]byte, 20)
	be.PutUint16(udp, 53)
	be.PutUint16(udp[4:], 20)
	udp[10] = 0x80
	udp[11] = 3
	add(ipFrame(17, udp), "nxdomain")
	udp[11] = 2
	add(ipFrame(17, udp), "servfail")
	add(ipFrame(1, []byte{3, 1, 0, 0, 0, 0, 0, 0}), "unreachable")
	arp := make([]byte, 42)
	be.PutUint16(arp[12:], 0x806)
	copy(arp[14:], []byte{0, 1, 8, 0, 6, 4, 0, 2})
	arp[28] = 10
	arp[22] = 2
	add(arp, "")
	arp[23] = 42
	add(arp, "arp_change")
}
func TestPcapNG(t *testing.T) {
	b := append(make([]byte, 14), 1, 2, 3)
	c, _ := newCollector(Config{Interface: 1})
	stamp := time.UnixMicro(1771000000123456)
	c.add(b, 70, stamp)
	b[14] = 99
	var out bytes.Buffer
	if e := WriteNG(&out, c.report); e != nil {
		t.Fatal(e)
	}
	raw := out.Bytes()
	le := binary.LittleEndian
	for i, k := range []uint32{0x0a0d0d0a, 1, 6} {
		if len(raw) < 12 || le.Uint32(raw) != k {
			t.Fatal(i)
		}
		size := int(le.Uint32(raw[4:]))
		if size > len(raw) || size%4 != 0 || int(le.Uint32(raw[size-4:])) != size {
			t.Fatal(size)
		}
		switch i {
		case 0:
			if size != 28 || le.Uint32(raw[8:]) != 0x1a2b3c4d || le.Uint16(raw[12:]) != 1 {
				t.Fatal("section")
			}
		case 1:
			if le.Uint16(raw[8:]) != 1 || le.Uint32(raw[12:]) != 65535 {
				t.Fatal("IDB")
			}
		case 2:
			us := int64(le.Uint32(raw[12:]))<<32 | int64(le.Uint32(raw[16:]))
			if us != stamp.UnixMicro() || le.Uint32(raw[20:]) != 17 || le.Uint32(raw[24:]) != 70 || raw[28+14] != 1 {
				t.Fatal("EPB")
			}
		}
		raw = raw[size:]
	}
	if len(raw) != 0 {
		t.Fatal("trailing bytes")
	}
}
func TestLimitsAndFilters(t *testing.T) {
	for _, cfg := range []Config{{Interface: 0}, {Interface: 1, Seconds: 61}, {Interface: 1, Port: -1}, {Interface: 1, IP: "192.0.2.1/24"}, {Interface: 1, Filter: "src host"}} {
		if _, e := newCollector(cfg); e == nil {
			t.Fatal(cfg)
		}
	}
	c, _ := newCollector(Config{Interface: 1, Filter: "http,https", IP: "192.0.2.2", Port: 443})
	tcp := make([]byte, 20)
	tcp[12] = 80
	be.PutUint16(tcp, 22)
	c.add(ipFrame(6, tcp), 54, time.Now())
	be.PutUint16(tcp, 443)
	c.add(ipFrame(6, tcp), 54, time.Now())
	if len(c.report.Packets) != 1 || c.report.Packets[0].Protocol != "HTTPS" {
		t.Fatal(c.report)
	}
	c, _ = newCollector(Config{Interface: 1})
	b := make([]byte, 15)
	for i := 1; i <= MaxPackets; i++ {
		if c.add(b, len(b), time.Now()) != (i < MaxPackets) {
			t.Fatal(i)
		}
	}
	if !strings.Contains(c.report.Reason, "5000") {
		t.Fatal(c.report.Reason)
	}
	c.size = MaxBytes
	if c.add(b, len(b), time.Now()) {
		t.Fatal("byte cap")
	}
	for i := 0; i <= 54; i++ {
		decode(ipFrame(6, tcp)[:i])
	}
}
