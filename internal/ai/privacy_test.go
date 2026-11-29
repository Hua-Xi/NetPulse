package ai

import (
	"strings"
	"testing"
)

func TestPrivacyBidirectionalExact(t *testing.T) {
	m := NewMasker([]string{"192.168.1.1"})
	for _, s := range []string{"192.168.1.1 / 192.168.1.10 / 192.168.1.100:443", "http://[fd12::8]:8080?q=10.0.0.3", "fe80::ae%12/64 198.19.0.4 ::ffff:192.168.1.10", "HOST_1 HOST_10 GATEWAY LITERAL_2", "device:192.168.1.50:8080 device:fd12::8", "网卡:fd12::8", "dns:192.168.1.1, 192.168.1.1. 100.64.5.1", "ip=10.10.10.10；对照 8.8.8.8"} {
		enc := m.Mask(s)
		if got := m.Restore(enc); got != s {
			t.Fatalf("%q => %q => %q", s, enc, got)
		}
		for _, ip := range []string{"192.168.", "fd12::", "fe80::", "198.19.", "100.64.", "10.10.10.10"} {
			if strings.Contains(enc, ip) {
				t.Fatalf("address visible: %s", enc)
			}
		}
	}
	if m.Mask("192.168.1.1") != "GATEWAY" || m.Mask("8.8.8.8") != "8.8.8.8" {
		t.Fatal("gateway/public mapping")
	}
}
