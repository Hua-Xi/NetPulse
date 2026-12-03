// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCertificateFieldsAndValidity(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cert := &x509.Certificate{
		Subject:  pkix.Name{CommonName: "Synology", Organization: []string{"Synology Lab"}},
		DNSNames: []string{"nas.lan"}, NotBefore: now.Add(-48 * time.Hour), NotAfter: now.Add(-time.Hour),
	}
	got := certificateIdentity(cert, now)
	if got.CommonName != "Synology" || !reflect.DeepEqual(got.Organization, []string{"Synology Lab"}) ||
		!reflect.DeepEqual(got.DNSNames, []string{"nas.lan"}) || got.Validity != "证书已过期" || got.NotAfter != "2026-11-30T23:00:00Z" {
		t.Fatalf("unexpected certificate identity: %+v", got)
	}
	row := Device{}
	applyFingerprint(&row, &got, nil, fingerprintHint{})
	if row.Vendor != "群晖" || !slices.Contains(row.Badges, "证书已过期") {
		t.Fatalf("certificate evidence missing: %+v", row)
	}
}

func TestNTLMIdentityAndMalformedTargetInfo(t *testing.T) {
	msg := make([]byte, 56)
	copy(msg, "NTLMSSP\x00")
	binary.LittleEndian.PutUint32(msg[8:], 2)
	binary.LittleEndian.PutUint32(msg[20:], 0x02000000)
	binary.LittleEndian.PutUint32(msg[44:], 56)
	msg[48] = 10
	binary.LittleEndian.PutUint16(msg[50:], 19045)
	for i, value := range []string{"FILE-SRV", "FIELD", "file-srv.field.lan"} {
		msg = binary.LittleEndian.AppendUint16(msg, uint16(i+1))
		msg = binary.LittleEndian.AppendUint16(msg, uint16(len(value)*2))
		for _, char := range value {
			msg = binary.LittleEndian.AppendUint16(msg, uint16(char))
		}
	}
	msg = append(msg, 0, 0, 0, 0)
	binary.LittleEndian.PutUint16(msg[40:], uint16(len(msg)-56))
	want := SMBIdentity{Computer: "FILE-SRV", Domain: "FIELD", DNSHost: "file-srv.field.lan", Version: "10.0.19045"}
	if got := parseNTLMChallenge(append([]byte{0xa1, 0x40}, msg...)); got == nil || *got != want {
		t.Fatalf("unexpected SMB identity: %+v", got)
	}
	if parseNTLMChallenge(msg[:len(msg)-1]) != nil {
		t.Fatal("accepted truncated target info")
	}
	binary.LittleEndian.PutUint16(msg[58:], 600)
	if parseNTLMChallenge(msg) != nil {
		t.Fatal("accepted invalid attribute length")
	}
}

func TestFaviconAndReadOnlyBadges(t *testing.T) {
	raw := []byte("field icon fixture")
	hash := faviconHash(raw)
	old, present := faviconHints[hash]
	faviconHints[hash] = fingerprintHint{"海康威视", "摄像机"}
	t.Cleanup(func() {
		if present {
			faviconHints[hash] = old
		} else {
			delete(faviconHints, hash)
		}
	})
	row := Device{Open: []int{23, 80}, Activation: "false"}
	applyFingerprint(&row, nil, nil, matchFavicon(raw))
	if row.Vendor != "海康威视" || !slices.Contains(row.Evidence, "L3-Favicon") ||
		!reflect.DeepEqual(row.Badges, []string{"明文 Telnet 开放", "未激活设备"}) || !strings.Contains(row.Summary(), "明文 Telnet 开放") {
		t.Fatalf("fingerprint and badge mismatch: %+v", row)
	}
	if matchFavicon([]byte("unknown icon")).vendor != "" {
		t.Fatal("unknown icon should produce no guess")
	}
}

func TestMergeEvidenceAndDoNotHideConflictingHardware(t *testing.T) {
	ip := "192.168.9.20"
	rows := mergeDevice(nil, Device{IP: ip, Vendor: "OUI Name", Evidence: []string{"L3-TCP"}, Open: []int{23}})
	rows = mergeDevice(rows, Device{IP: ip, MAC: "02-00-00-00-00-20", Name: "DS-2CD", Vendor: "海康威视",
		Kind: "摄像机", Activation: "false", Evidence: []string{"SADP"}})
	rows = mergeDevice(rows, Device{IP: ip, MAC: "02:00:00:00:00:20", Vendor: "Other", Port: "Gi1/0/4", VLAN: "120",
		Evidence: []string{"L3-SNMP", "L3-TLS"}})
	if len(rows) != 1 || rows[0].MAC != "02:00:00:00:00:20" || rows[0].Name != "DS-2CD" ||
		rows[0].Vendor != "海康威视" || rows[0].Port != "Gi1/0/4" || rows[0].VLAN != "120" ||
		!slices.Contains(rows[0].Badges, "未激活设备") || len(rows[0].Evidence) != 4 {
		t.Fatalf("expected one fused row with all evidence: %+v", rows)
	}
	rows = mergeDevice(rows, Device{IP: ip, MAC: "02:00:00:00:00:21", Name: "other"})
	rows = mergeDevice(rows, Device{IP: ip, Name: "ambiguous", Evidence: []string{"L3-ONVIF"}})
	if len(rows) != 2 || rows[0].Name != "DS-2CD" || rows[1].Name != "other" {
		t.Fatalf("ambiguous observation was attributed to a device: %+v", rows)
	}
}

func TestMergeLinkLocalUsesIPv4ForDeviceActions(t *testing.T) {
	const hardware = "02:01:02:03:04:05"
	const addr = "fe80::1:2ff:fe03:405"
	ipv6 := Device{IP: addr, LinkIPv6: addr, MAC: hardware, Segment: "IPv6 链路本地", Evidence: []string{"L2-IPv6"}}
	ipv4 := Device{IP: "192.168.50.2", MAC: hardware, Segment: "192.168.50.0/24", Evidence: []string{"L3-TCP"}}
	for _, order := range [][2]Device{{ipv4, ipv6}, {ipv6, ipv4}} {
		got := mergeDevice(mergeDevice(nil, order[0]), order[1])
		if len(got) != 1 || got[0].IP != ipv4.IP || got[0].Segment != ipv4.Segment || got[0].LinkIPv6 != addr || len(got[0].Evidence) != 2 {
			t.Fatal(got)
		}
	}
}
