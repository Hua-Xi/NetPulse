package toolbox

import (
	"bytes"
	"context"
	"encoding/asn1"
	"encoding/json"
	"strings"
	"testing"

	"netpulse.mobile/internal/network"
)

func TestLocalSourcesAndSinglePeer(t *testing.T) {
	links := network.Links{Interfaces: []network.Interface{
		{Name: "wlan0", IP: "192.168.7.3", Prefix: 24, Transport: "wifi"},
		{Name: "rmnet0", IP: "10.23.4.5", Prefix: 8, Transport: "cellular"},
	}}
	if _, err := LAN(links, "wlan0", "10.23.4.5"); err == nil {
		t.Fatal("wrong link accepted")
	}
	if _, err := LAN(links, "rmnet0", "10.23.4.5"); err == nil {
		t.Fatal("cellular accepted")
	}
	p, err := LAN(links, "wlan0", "192.168.7.3")
	if err != nil || broadcast(p).String() != "192.168.7.255" {
		t.Fatal(p, err)
	}
	for _, host := range []string{"127.0.0.1", "8.8.8.8", "192.168.7.0", "192.168.7.255", "192.168.7.3", "192.168.8.1", "192.168.7.0/24", "example.org"} {
		if _, err := peer(p, host); err == nil {
			t.Fatal(host)
		}
	}
	if _, err := peer(p, "192.168.7.250"); err != nil {
		t.Fatal(err)
	}
}
func prefixLength(bits int) *int { return &bits }

func TestSubnetMACAndMagic(t *testing.T) {
	for _, c := range []string{"10.0.0.7/24", "10.0.0.7/255.255.255.0", "　１０．０。０．７／２４　", "１０。０。０。７／２５５．２５５．２５５．０"} {
		got, e := CIDR(c, prefixLength(26))
		if e != nil || got.Prefix != "10.0.0.0/24" || got.Mask != "255.255.255.0" || got.Addresses != "256" || len(got.Parts) != 4 || got.Parts[3] != "10.0.0.192/26" {
			t.Fatal(got, e)
		}
	}
	if _, e := CIDR("10.0.0.1/255.0.255.0", prefixLength(24)); e == nil {
		t.Fatal("noncontiguous mask")
	}
	if _, e := CIDR("::/0", prefixLength(128)); e == nil {
		t.Fatal("unbounded split")
	}
	v, e := CIDR("2001:db8::1/126", prefixLength(127))
	if e != nil || len(v.Parts) != 2 || v.Last != "2001:db8::3" {
		t.Fatal(v, e)
	}
	for _, mac := range []string{"743989000102", "7439-8900-0102", "7439.8900.0102", "74:39:89:00:01:02"} {
		v, e := MAC(mac)
		if e != nil || v.Plain != "743989000102" || !strings.Contains(strings.ToLower(v.Vendor), "tp-link") {
			t.Fatal(v, e)
		}
		b, e := Magic(mac)
		if e != nil || len(b) != 102 || !bytes.Equal(b[:6], bytes.Repeat([]byte{255}, 6)) || !bytes.Equal(b[6:], bytes.Repeat(b[6:12], 16)) {
			t.Fatal("invalid magic")
		}
	}
	if _, e := Magic("ff:ff:ff:ff:ff:ff"); e == nil {
		t.Fatal("multicast MAC accepted")
	}
}

func TestSubnetTrimsPrefixSeparator(t *testing.T) {
	for _, in := range []string{"192.168.10.5 / 26", "192.168.10.5／26", "　１９２．１６８。１０．５　／　２６　", "192.168.10.5 / 255.255.255.192"} {
		net, err := CIDR(in, nil)
		if err != nil || net.Prefix != "192.168.10.0/26" || net.Mask != "255.255.255.192" {
			t.Errorf("%q: got %+v, err %v", in, net, err)
		}
	}
	if _, err := CIDR("192.168.10.5 / 2 6", nil); err == nil {
		t.Fatal("space inside the prefix length must remain invalid")
	}
}

func TestDiffHidesUnknownValuesAndWarnsWithoutLeaks(t *testing.T) {
	before := "vlan 12\nenable password OLD-PRIVATE\n-----BEGIN PRIVATE KEY-----\nSECRET-B64-OLD\n-----END PRIVATE KEY-----"
	after := "vlan 32\nsnmp-server community SECRET-IDENTIFIER ro\ntransport input telnet\nweird-private-token SECRET-B64-NEW"
	d, e := Diff(before, after)
	if e != nil || d.Added != 4 || d.Removed != 5 || len(d.Warnings) != 2 {
		t.Fatal(d, e)
	}
	raw, _ := json.Marshal(d)
	for _, secret := range []string{"PRIVATE", "SECRET", "weird-private-token"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("secret in response")
		}
	}
	if !bytes.Contains(raw, []byte("vlan 32")) {
		t.Fatal("lost benign command")
	}
	same, _ := Diff(after, after)
	if same.Added != 0 || len(same.Lines) != 0 || len(same.Warnings) != 2 {
		t.Fatal(same)
	}
}

func TestSNMPDiscoveryMatchesCorrelatedV3Response(t *testing.T) {
	raw, e := discoveryPacket(123)
	if e != nil {
		t.Fatal(e)
	}
	if engineResponse(raw, 123) {
		t.Fatal("looped request accepted")
	}
	var m snmpPacket
	if _, e = asn1.Unmarshal(raw, &m); e != nil || m.Header.ID != 123 || m.Header.Model != 3 {
		t.Fatal(m, e)
	}
	var s scoped
	if _, e = asn1.Unmarshal(m.Data.FullBytes, &s); e != nil {
		t.Fatal(e)
	}
	s.PDU.FullBytes = nil
	s.PDU.Tag = 8
	m.Security, _ = asn1.Marshal(usm{Engine: []byte{1, 2, 3, 4, 5}})
	m.Data, _ = rawDER(s)
	ack, _ := asn1.Marshal(m)
	if !engineResponse(ack, 123) || engineResponse(ack, 124) || engineResponse([]byte("bogus"), 123) {
		t.Fatal("reply matching")
	}
}
func TestMorseStopsAtCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n, e := pulses(ctx, func(seq int) error { cancel(); return nil })
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestDefaultCommunityWeakPasswordAndLoopEvidence(t *testing.T) {
	config := "interface GigabitEthernet0/1\nswitchport mode trunk\nsnmp-agent community write private\nusername carol password 0 admin123\nusername jane password 7 090807\n"
	result, err := Diff("", config)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 4 {
		t.Fatal(result.Warnings)
	}
	raw, _ := json.Marshal(result)
	for _, secret := range []string{"admin123", "carol", "jane", "private", "090807"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatal("configuration secret escaped")
		}
	}
	if !bytes.Contains(raw, []byte("GigabitEthernet0/1")) {
		t.Fatal("safe interface missing from diff")
	}
	result, err = Diff(config, config+"stp enable\n")
	if err != nil || len(result.Warnings) != 3 {
		t.Fatal(result.Warnings, err)
	}
}

func TestOptionalSplitPrefix(t *testing.T) {
	zero := 0
	if _, err := CIDR("10.0.2.15/24", &zero); err == nil {
		t.Fatal("explicit /0 cannot be a subnet of /24")
	}
	for _, tc := range []struct {
		cidr  string
		split *int
		want  string
	}{
		{"10.0.2.15/24", nil, "10.0.2.0/24"},
		{"0.0.0.0/0", &zero, "0.0.0.0/0"},
	} {
		result, err := CIDR(tc.cidr, tc.split)
		if err != nil || len(result.Parts) != 1 || result.Parts[0] != tc.want {
			t.Fatalf("%s: %+v, %v", tc.cidr, result, err)
		}
	}
}
