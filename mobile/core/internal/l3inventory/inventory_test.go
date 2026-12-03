package l3inventory

import (
	"context"
	"encoding/binary"
	"net/netip"

	"testing"
	"time"

	"netpulse.mobile/internal/discovery"
)

func TestScopeBounds(t *testing.T) {
	got, e := scope("192.168.1.0/30,192.168.1.1/32,10.1.0.0/31")
	if e != nil || len(got) != 4 {
		t.Fatal(got, e)
	}
	for _, raw := range []string{"0.0.0.0/0", "1.1.1.1", "bad", "::/32", "10.0.0.0/16"} {
		if _, e := scope(raw); e == nil {
			t.Fatal("accepted", raw)
		}
	}
}
func TestNBNSNodeStatusRequiresAnswerAndValidLengths(t *testing.T) {
	b := []byte{0x12, 0x34, 0x84, 0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0x21, 0, 1, 0, 0, 0, 0, 0, 0, 2}
	b = append(b, []byte("NAS            ")...)
	b = append(b, 0, 0, 0)
	b = append(b, []byte("WORKGROUP      ")...)
	b = append(b, 0, 0x80, 0)
	b = append(b, 2, 3, 4, 5, 6, 7, 0, 0)
	binary.BigEndian.PutUint16(b[21:23], uint16(len(b)-23))
	name, mac, group := nbStatus(b, 0x1234)
	if name != "NAS" || mac != "02:03:04:05:06:07" || group != "WORKGROUP" {
		t.Fatal(name, mac, group)
	}
	if _, mac, _ := nbStatus(b, 0x1235); mac != "" {
		t.Fatal("accepted unrelated reply")
	}
	for i := 0; i < len(b); i++ {
		if _, mac, _ := nbStatus(b[:i], 0x1234); mac != "" {
			t.Fatal("truncation", i)
		}
	}
}
func TestDirectedONVIFUsesStandardProbeAndMetadata(t *testing.T) {
	if len(discovery.InventoryONVIFProbe()) == 0 {
		t.Fatal("missing request")
	}
	ds := discovery.Parse("ONVIF", []byte(`<Envelope><Body><ProbeMatches><ProbeMatch><Scopes>onvif://www.onvif.org/hardware/IPC%20Lab</Scopes><XAddrs>http://10.1.1.8/onvif/device_service</XAddrs></ProbeMatch></ProbeMatches></Body></Envelope>`), "10.1.1.8")
	if len(ds) != 1 || ds[0].Model != "IPC Lab" || len(ds[0].URLs) == 0 {
		t.Fatal(ds)
	}
}
func TestRejectedScopeAndCancelledInventory(t *testing.T) {
	m := Manager{}
	c := Config{Scope: "10.1.1.0/24"}
	if m.Start(context.Background(), c, 32, nil) == nil {
		t.Fatal("missing site scope confirmation")
	}
	c.Confirmed = true
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if e := m.Start(ctx, c, 32, nil); e != nil {
		t.Fatal(e)
	}
	m.Close()
	s := m.Status()
	if s.Running || s.Error == "" || time.Since(start) > time.Second {
		t.Fatal(s)
	}
	if m.Start(context.Background(), c, 32, nil) == nil {
		t.Fatal("started after close")
	}
}
func TestTCPRefusalIsPositiveEvidence(t *testing.T) {
	// Only local loopback is contacted. Loopback is excluded from operator-entered ranges.
	d := observe(context.Background(), netip.MustParseAddr("127.0.0.1"), "")
	if d.RTT < 1 || len(d.Evidence) == 0 || d.Evidence[0] != "L3-TCP" {
		t.Fatal(d)
	}
}

func TestXAddrsStayOnTarget(t *testing.T) {
	ip := netip.MustParseAddr("10.1.2.8")
	b := []byte(`<Envelope><Body><ProbeMatches><ProbeMatch><XAddrs>http://10.1.2.8:8080/onvif/device_service?x=1 http://10.1.2.9/ http://admin:pw@10.1.2.8/</XAddrs></ProbeMatch></ProbeMatches></Body></Envelope>`)
	urls := serviceURLs(b, ip)
	if len(urls) != 1 || urls[0] != "http://10.1.2.8:8080/onvif/device_service" {
		t.Fatal(urls)
	}
}

func TestGatewaySelectionAndCancellation(t *testing.T) {
	ips, e := scope("10.1.1.0/24,10.1.2.0/24,192.168.1.4")
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	skipped := reachableScopes(context.Background(), ips, func(ctx context.Context, ip netip.Addr) bool {
		seen[ip.String()] = true
		return ip.String() == "10.1.2.254"
	})
	if len(skipped) != 1 || skipped[0] != "10.1.1.0/24" || len(ips) != 255 || len(seen) != 4 {
		t.Fatal(skipped, seen, len(ips))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reachableScopes(ctx, ips, func(context.Context, netip.Addr) bool { t.Fatal("probed after cancellation"); return false })
}
