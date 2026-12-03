// SPDX-License-Identifier: GPL-3.0-only
package discovery

import (
	"encoding/binary"
	"hash/crc32"
	"net/netip"
	"slices"
	"testing"
)

func TestVendorLinkDiscovery(t *testing.T) {
	const IP = "192.168.50.2"
	macBytes := []byte{0x02, 1, 2, 3, 4, 5}
	mndp := []byte{0, 0, 0, 1}
	for _, v := range []struct {
		idx  uint16
		data []byte
	}{{1, macBytes}, {5, []byte("靠门交换机")}, {7, []byte("7.17")}, {8, []byte("MikroTik")}, {12, []byte("RB5009")}, {16, []byte("ether1")}} {
		mndp = binary.BigEndian.AppendUint16(mndp, v.idx)
		mndp = binary.BigEndian.AppendUint16(mndp, uint16(len(v.data)))
		mndp = append(mndp, v.data...)
	}
	ubnt := []byte{1, 0, 0, 0}
	for _, v := range []struct {
		idx  byte
		data []byte
	}{{2, append(append([]byte(nil), macBytes...), 192, 168, 50, 2)}, {3, []byte("6.3")}, {11, []byte("Uplink")}, {12, []byte("UAP")}} {
		ubnt = append(ubnt, v.idx)
		ubnt = binary.BigEndian.AppendUint16(ubnt, uint16(len(v.data)))
		ubnt = append(ubnt, v.data...)
	}
	binary.BigEndian.PutUint16(ubnt[2:], uint16(len(ubnt)-4))
	tdpJSON := []byte(`{"error_code":0,"result":{"device_type":"Router","device_model":"MERCURY-MR","ip":"192.168.50.2","mac":"02-01-02-03-04-05","firmware_version":"1.9"}}`)
	tdp := append(make([]byte, 16), tdpJSON...)
	tdp[0], tdp[3] = 2, 1
	binary.BigEndian.PutUint16(tdp[4:], uint16(len(tdpJSON)))
	copy(tdp[12:], []byte{0x5a, 0x6b, 0x7c, 0x8d})
	binary.BigEndian.PutUint32(tdp[12:], crc32.ChecksumIEEE(tdp))
	body := []byte(`{"params":{"deviceInfo":{"DeviceType":"IPC-Test","Mac":"02:01:02:03:04:05","SerialNo":"DH-LOCAL-123456","Version":"2.1","IPv4Address":{"IPAddress":"192.168.50.2"}}}}`)
	dhip := append(make([]byte, 32), body...)
	copy(dhip[4:], "DHIP")
	binary.LittleEndian.PutUint32(dhip[16:], uint32(len(body)))
	binary.LittleEndian.PutUint32(dhip[24:], uint32(len(body)))
	for _, tc := range []struct {
		proto, badge, vendor, version string
		raw                           []byte
	}{
		{"MNDP", "L2-MNDP", "MikroTik", "7.17", mndp}, {"UBNT", "L2-UBNT", "Ubiquiti", "6.3", ubnt},
		{"TDP", "L2-TDP", "水星", "1.9", tdp}, {"DHIP", "L2-Dahua", "大华", "2.1", dhip},
	} {
		got := Parse(tc.proto, tc.raw, IP)
		if len(got) != 1 || got[0].IP != IP || got[0].MAC != "02:01:02:03:04:05" || got[0].Vendor != tc.vendor ||
			got[0].Firmware != tc.version || !slices.Contains(got[0].Protocols, tc.badge) {
			t.Errorf("%s: %+v", tc.proto, got)
		}
		if got := Parse(tc.proto, tc.raw[:6], IP); len(got) != 0 {
			t.Errorf("accepted truncated %s", tc.proto)
		}
	}
}
func TestEUI64(t *testing.T) {
	for _, tc := range []struct{ ip, mac string }{{"fe80::211:22ff:fe33:4455", "00:11:22:33:44:55"}, {"fe80::1234", ""}, {"2001:db8::211:22ff:fe33:4455", ""}, {"fe80::311:22ff:fe33:4455", ""}} {
		if got := eui64MAC(netip.MustParseAddr(tc.ip)); got != tc.mac {
			t.Errorf("%s -> %s; want %s", tc.ip, got, tc.mac)
		}
	}
}

func TestRoundMergeKeepsBothAddressFamilies(t *testing.T) {
	const hardware = "02:01:02:03:04:05"
	const link = "fe80::1:2ff:fe03:405"
	ipv4 := Device{IP: "192.168.50.2", MAC: hardware, Vendor: "海康威视", Protocols: []string{"SADP"}}
	ipv6 := Device{IP: link, LinkIPv6: link, MAC: hardware, Protocols: []string{"L2-IPv6"}}
	for _, order := range [][2]Device{{ipv4, ipv6}, {ipv6, ipv4}} {
		got := Merge(Result{Devices: []Device{order[0]}}, Result{Devices: []Device{order[1]}, Rounds: 1}).Devices
		if len(got) != 1 || got[0].IP != ipv4.IP || got[0].LinkIPv6 != link ||
			!slices.Contains(got[0].Protocols, "SADP") || !slices.Contains(got[0].Protocols, "L2-IPv6") {
			t.Fatal(got)
		}
	}
}
