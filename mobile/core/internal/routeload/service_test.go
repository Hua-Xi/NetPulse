// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServiceRequiresPairedPrivateTargetAndConfirmation(t *testing.T) {
	s := new(Service)
	base := Request{Method: "paired", Source: "192.168.1.10", Target: "192.168.2.10:37932",
		PIN: "1234", Scenario: "office", Mode: "low"}
	for _, change := range []func(*Request){
		func(q *Request) { q.Target = "198.51.100.1:37932" },
		func(q *Request) { q.Target = "192.168.2.10:443" },
		func(q *Request) { q.Target = "192.168.1.10:37932" },
		func(q *Request) { q.PIN = "１２３４" },
		func(q *Request) { q.Mode = "extreme" },
		func(q *Request) { q.Method = "single" },
		func(q *Request) { q.Guard = "203.0.113.1" },
	} {
		q := base
		change(&q)
		if err := s.Start(q, Link{Prefix: netip.MustParsePrefix("192.168.1.0/24")}, false, nil, nil, ""); err == nil {
			s.Stop()
			t.Fatalf("started an invalid request: %+v", q)
		}
		if s.View(nil, "").Client.Running {
			t.Fatal("invalid request changed activity")
		}
	}
}

func TestServiceSavesOnlyMeasuredResultForSameSite(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "site1.json")
	two := filepath.Join(dir, "site2.json")
	s := Service{
		baselinePath: one,
		status: ClientStatus{Result: &Measurement{
			Method: "paired", Scenario: "office", Mode: "low", Stable: 35, AtLeast: true,
			Rows: []Row{{Devices: 35, Feel: "流畅"}},
		}},
	}
	if err := s.SaveBaseline(two); err == nil {
		t.Fatal("allowed another site's result")
	}
	if err := s.SaveBaseline(one); err != nil {
		t.Fatal(err)
	}
	cached := s.View(nil, one).Baseline
	if cached == nil || cached.Stable != 35 || !cached.AtLeast {
		t.Fatalf("failed to read saved measurement: %+v", cached)
	}
	raw, err := os.ReadFile(one)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"pin"`, `"url"`, `"source"`, `"target"`} {
		if strings.Contains(string(raw), key) {
			t.Fatalf("unexpected secret field %s in baseline", key)
		}
	}
}

func TestSingleServiceUsesConfiguredIPv4Resolver(t *testing.T) {
	s := new(Service)
	host := make(chan string, 2)
	s.SetResolver(func(_ context.Context, name string) ([]net.IPAddr, error) {
		host <- name
		return []net.IPAddr{
			{IP: net.ParseIP("2001:db8::1")},
			{IP: net.IP{1, 2, 3}},
			{IP: net.ParseIP("::ffff:192.168.1.20")},
		}, nil
	})
	baseline := make(chan struct{}, 1)
	stopBeforeDownload := func(ctx context.Context) (time.Duration, error) {
		// The baseline runs after IPv4 resolution. Cancel before any network dial.
		s.mu.Lock()
		s.cancel()
		s.mu.Unlock()
		baseline <- struct{}{}
		return 0, ctx.Err()
	}
	q := Request{Method: "single", Source: "192.168.1.10", Target: "https://speed.example.test/probe.bin",
		Scenario: "office", Mode: "low", Confirmed: true}
	if err := s.Start(q, Link{}, true, nil, stopBeforeDownload, ""); err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	select {
	case <-baseline:
	case <-time.After(3 * time.Second):
		t.Fatalf("custom IPv4 resolution did not reach the baseline: %+v", s.View(nil, "").Client)
	}
	s.Stop()
	select {
	case got := <-host:
		if got != "speed.example.test" {
			t.Fatalf("resolver received unexpected hostname %q", got)
		}
	default:
		t.Fatal("resolver was not called")
	}
	if len(host) != 0 {
		t.Fatal("single test resolved the hostname more than once")
	}
}

func TestServiceDistinguishesDefaultFromExplicitZero(t *testing.T) {
	zero := 0
	for _, tc := range []struct {
		limit *int
		want  int
	}{
		{nil, 50}, {&zero, 0},
	} {
		service := new(Service)
		// The invalid URL completes without making outbound requests.
		q := Request{Method: "single", LimitMbps: tc.limit, Source: "192.168.15.2", Target: "invalid",
			Scenario: "office", Mode: "low", Confirmed: true}
		if err := service.Start(q, Link{}, false, nil, nil, ""); err != nil {
			t.Fatal(err)
		}
		service.Stop()
		result := service.View(nil, "").Client.Result
		if result == nil || result.LimitMbps == nil || *result.LimitMbps != tc.want {
			t.Fatalf("requested %v, expected %d Mbps, got %+v", tc.limit, tc.want, result)
		}
	}
}
