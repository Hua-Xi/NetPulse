package ping

import (
	"context"
	"net"
	"testing"
)

func TestDualStackEvidence(t *testing.T) {
	c := Config{Protocol: "http", Target: "https://server.example:8443/path", Address: "192.0.2.9", alternateV6: "2001:db8::9", TimeoutMS: 500}
	check := func(_ context.Context, other Config, _ Sample) Sample {
		if other.Protocol != "tcp" || other.Port != 8443 || other.Address != "2001:db8::9" {
			t.Fatal(other)
		}
		return Sample{Status: "unreachable"}
	}
	if familyHint(context.Background(), c, Sample{}, check, nil) == "" {
		t.Fatal("missing HTTP IPv6 path evidence")
	}
	ok := func(context.Context, Config, Sample) Sample { return Sample{Status: "success"} }
	if familyHint(context.Background(), c, Sample{}, ok, nil) != "" {
		t.Fatal("healthy dual-stack endpoint")
	}
	c = Config{Protocol: "dns", DNSType: "A", Target: "10.0.0.53", Address: "10.0.0.53", TimeoutMS: 500, DNSName: "office.example"}
	extra := func(_ context.Context, other Config, _ Sample) Sample {
		if other.DNSType != "AAAA" || other.Target != c.Target || other.DNSName != c.DNSName {
			t.Fatal(other)
		}
		return Sample{Status: "success", Answers: []string{"2001:db8::2"}}
	}
	localRoute := func(_ context.Context, ip net.IP) bool { return ip.To4() != nil }
	if familyHint(context.Background(), c, Sample{Answers: []string{"192.0.2.2"}}, extra, localRoute) == "" {
		t.Fatal("missing route diagnosis")
	}
	if familyHint(context.Background(), c, Sample{}, extra, localRoute) != "" {
		t.Fatal("single-family false positive")
	}
}
