// SPDX-License-Identifier: GPL-3.0-only
package packetdiag

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

var hw1 = []byte{2, 1, 2, 3, 4, 5}
var hw2 = []byte{2, 1, 2, 3, 4, 6}

func eth(typ uint16, mac, dest, data []byte) []byte {
	header := append(append([]byte(nil), dest...), mac...)
	return append(binary.BigEndian.AppendUint16(header, typ), data...)
}
func ipFrame(src, dst string, proto byte, mac, data []byte) []byte {
	ip := make([]byte, 20)
	ip[0], ip[9] = 0x45, proto
	be.PutUint16(ip[2:], uint16(len(ip)+len(data)))
	copy(ip[12:], netip.MustParseAddr(src).AsSlice())
	copy(ip[16:], netip.MustParseAddr(dst).AsSlice())
	return eth(0x800, mac, []byte{255, 255, 255, 255, 255, 255}, append(ip, data...))
}
func udp(src, dst string, sp, dp uint16, mac, data []byte) []byte {
	h := make([]byte, 8)
	be.PutUint16(h, sp)
	be.PutUint16(h[2:], dp)
	be.PutUint16(h[4:], uint16(8+len(data)))
	return ipFrame(src, dst, 17, mac, append(h, data...))
}
func tcpFrame(src, dst string, sp, dp uint16, flags byte, seq uint32) []byte {
	h := make([]byte, 20)
	be.PutUint16(h, sp)
	be.PutUint16(h[2:], dp)
	be.PutUint32(h[4:], seq)
	h[12], h[13] = 0x50, flags
	return ipFrame(src, dst, 6, hw1, h)
}

func TestLLDPCDPNeighbor(t *testing.T) {
	var tlvs []byte
	for _, tlv := range []struct {
		tag   uint16
		value []byte
	}{
		{1, append([]byte{4}, hw1...)}, {2, append([]byte{5}, []byte("Gi1/0/12")...)}, {5, []byte("机房一号")},
		{8, []byte{5, 1, 192, 168, 50, 2}}, {127, []byte{0, 0x80, 0xc2, 1, 0, 120}}, {0, nil},
	} {
		tlvs = binary.BigEndian.AppendUint16(tlvs, tlv.tag<<9|uint16(len(tlv.value)))
		tlvs = append(tlvs, tlv.value...)
	}
	cdp := []byte{0xaa, 0xaa, 3, 0, 0, 12, 0x20, 0, 2, 180, 0, 0}
	for _, tlv := range []struct {
		tag   uint16
		value []byte
	}{
		{1, []byte("Switch-B")}, {3, []byte("Gi0/2")}, {6, []byte("Cisco-Catalyst")}, {10, []byte{0, 30}},
	} {
		cdp = binary.BigEndian.AppendUint16(cdp, tlv.tag)
		cdp = binary.BigEndian.AppendUint16(cdp, uint16(len(tlv.value)+4))
		cdp = append(cdp, tlv.value...)
	}
	a := New(nil, nil)
	now := time.Now()
	a.Observe(eth(0x88cc, hw1, []byte{1, 0x80, 0xc2, 0, 0, 0x0e}, tlvs), now)
	a.Observe(eth(uint16(len(cdp)), hw2, []byte{1, 0, 12, 204, 204, 204}, cdp), now)
	r := a.Report(now)
	if len(r.Neighbors) != 2 || r.Neighbors[0].VLAN != 120 || r.Neighbors[0].Management != "192.168.50.2" ||
		r.Neighbors[0].Port != "Gi1/0/12" || r.Neighbors[0].Name != "机房一号" ||
		r.Neighbors[1].VLAN != 30 || r.Neighbors[1].Name != "Switch-B" || r.Neighbors[1].Model != "Cisco-Catalyst" {
		t.Fatal(r.Neighbors)
	}
	if strings.Contains(r.Redacted, "192.168") || strings.Contains(r.Redacted, "Switch-B") {
		t.Fatal(r.Redacted)
	}
}

func TestPassiveConflictsAndForeignSubnet(t *testing.T) {
	a := New([]netip.Prefix{netip.MustParsePrefix("192.168.50.20/24")}, func(string) string { return "fixture vendor" })
	now := time.Now()
	for i, mac := range [][]byte{hw1, hw2} {
		arp := []byte{0, 1, 8, 0, 6, 4, 0, 2, 0, 0, 0, 0, 0, 0, 10, 88, 0, 64, 0, 0, 0, 0, 0, 0, 10, 88, 0, 64}
		copy(arp[8:], mac)
		a.Observe(eth(0x806, mac, []byte{255, 255, 255, 255, 255, 255}, arp), now)
		server := []byte{192, 168, 50, byte(2 + i)}
		dhcp := make([]byte, 240)
		dhcp[0] = 2
		copy(dhcp[236:], []byte{99, 130, 83, 99})
		dhcp = append(dhcp, 53, 1, byte(2+3*i), 54, 4)
		dhcp = append(dhcp, server...)
		dhcp = append(dhcp, 255)
		ip, _ := netip.AddrFromSlice(server)
		a.Observe(udp(ip.String(), "255.255.255.255", 67, 68, mac, dhcp), now)
	}
	r := a.Report(now)
	if len(r.Findings) != 4 || r.Findings[0].Kind != "arp-conflict" || len(r.Findings[0].Devices) != 2 ||
		r.Findings[1].Kind != "dhcp-multiple" || len(r.Findings[1].Devices) != 2 || r.Findings[2].Target != "10.88.0.64" ||
		r.Findings[2].Devices[0].Vendor != "fixture vendor" {
		t.Fatalf("%+v", r.Findings)
	}
}

func TestCaptureDiagnosisEndpointEvidence(t *testing.T) {
	const local, target = "192.168.50.20", "192.168.50.42"
	now := time.Now()
	a := New(nil, nil)
	a.Observe(tcpFrame(local, target, 45000, 443, 2, 110), now)
	a.Observe(tcpFrame(local, target, 45000, 443, 2, 110), now.Add(time.Second))
	a.Observe(tcpFrame(target, local, 443, 45000, 4, 120), now.Add(time.Second))
	a.Observe(tcpFrame(local, target, 45001, 8443, 2, 200), now)
	question := dnsmessage.Question{Name: dnsmessage.MustNewName("private-cam.local."), Class: dnsmessage.ClassINET, Type: dnsmessage.TypeA}
	reply := dnsmessage.Message{Header: dnsmessage.Header{Response: true, RCode: dnsmessage.RCodeNameError, ID: 2}, Questions: []dnsmessage.Question{question}}
	raw, err := reply.Pack()
	if err != nil {
		t.Fatal(err)
	}
	a.Observe(udp(target, local, 53, 35000, hw2, raw), now)
	a.Observe(udp(target, local, 37020, 37020, hw2, []byte(`<ProbeAck><Result>riskPassword</Result></ProbeAck>`)), now)
	r := a.Report(now.Add(3 * time.Second))
	for _, want := range []string{"疑似 TCP 重传", "TCP 连接被重置", "TCP 建连未看到回应", "NXDOMAIN", "riskPassword", "192.168.50.42:8443"} {
		if !strings.Contains(r.Brief, want) {
			t.Errorf("missing %s in %s", want, r.Brief)
		}
	}
	for _, secret := range []string{local, target, "private-cam.local.", "02:01:02:03:04:05"} {
		if strings.Contains(r.Redacted, secret) {
			t.Errorf("unmasked %s in %s", secret, r.Redacted)
		}
	}
}
