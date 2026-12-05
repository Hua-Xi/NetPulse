// SPDX-License-Identifier: GPL-3.0-only

package routeload

import (
	"bytes"
	"context"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testSingleLimits() singleLimits {
	return singleLimits{
		maxTime: 3 * time.Second, maxBytes: 16384, bytesPerSec: 120000,
		watchInterval: 15 * time.Millisecond, replyTimeout: 10 * time.Millisecond,
	}
}

func TestSinglePinsIPv4AndKeepsHTTPSHostWithOneHTTP11Request(t *testing.T) {
	var requests, lookups, gateway atomic.Int32
	var originHost string
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Proto != "HTTP/1.1" || r.TLS.ServerName != "example.com" || r.Host != originHost {
			t.Errorf("protocol, TLS host or Host header lost: %s %s %s", r.Proto, r.TLS.ServerName, r.Host)
		}
		if !r.Close || r.Header.Get("Range") != "bytes=0-16383" || r.Header.Get("Accept-Encoding") != "identity" {
			t.Errorf("expected capped HTTP/1.1 download: %#v", r.Header)
		}
		// Deliberately ignore the requested range. Only the requested budget may be read by the client.
		_, _ = io.WriteString(w, strings.Repeat("q", 128<<10))
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	originHost = "example.com:" + u.Port()
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	deps := singleDependencies{
		lookup: func(_ context.Context, family, host string) ([]netip.Addr, error) {
			lookups.Add(1)
			if family != "ip4" || host != "example.com" {
				t.Errorf("unexpected resolver request: %s %s", family, host)
			}
			return []netip.Addr{netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("127.0.0.1")}, nil
		},
		allowLoopback: true, rootCAs: pool,
	}
	cfg := SingleConfig{
		URL: "https://" + originHost + "/test-data.bin", Authorized: true,
		GatewayProbe: func(_ context.Context) (time.Duration, error) {
			if gateway.Add(1) <= 3 {
				return 10 * time.Millisecond, nil
			}
			return 50 * time.Millisecond, nil
		},
	}
	result, err := runSingle(context.Background(), cfg, testSingleLimits(), deps)
	if err != nil {
		t.Fatal(err)
	}
	if lookups.Load() != 1 || requests.Load() != 1 || result.DownloadedBytes != 16384 || result.ElapsedMs < 125 {
		t.Fatalf("download must pin and pace one request: requests=%d lookups=%d result=%+v", requests.Load(), lookups.Load(), result)
	}
	if !result.GatewayAvailable || result.GatewayBaselineMs != 10 || result.GatewayP90Ms != 50 || !strings.Contains(result.Conclusion, "SQM") {
		t.Fatalf("gateway evidence was not used: %+v", result)
	}
}

func TestSingleStopsWithoutFollowingRedirectAndReportsRemoteLimits(t *testing.T) {
	var unexpected atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocked":
			w.WriteHeader(http.StatusForbidden)
		case "/limited":
			w.WriteHeader(http.StatusTooManyRequests)
		case "/redirect":
			http.Redirect(w, r, "/never", http.StatusTemporaryRedirect)
		default:
			unexpected.Add(1)
		}
	}))
	defer server.Close()
	deps := singleDependencies{allowLoopback: true}
	for i, path := range []string{"/blocked", "/limited"} {
		result, err := runSingle(context.Background(), SingleConfig{URL: server.URL + path, Authorized: true}, testSingleLimits(), deps)
		code := []int{403, 429}[i]
		if err != nil || !result.Limited || !strings.Contains(result.Reason, fmt.Sprint(code)) || result.DownloadedBytes != 0 {
			t.Fatalf("unexpected HTTP %d result: %+v %v", code, result, err)
		}
	}
	_, err := runSingle(context.Background(), SingleConfig{URL: server.URL + "/redirect", Authorized: true}, testSingleLimits(), deps)
	if err == nil || unexpected.Load() != 0 {
		t.Fatalf("expected redirect refusal without a follow-up request: %v", err)
	}
	_, err = runSingle(context.Background(), SingleConfig{URL: server.URL + "/never"}, testSingleLimits(), deps)
	if err == nil || unexpected.Load() != 0 {
		t.Fatalf("unauthorized target must stay untouched: %v", err)
	}
}

func TestSingleRejectsExternalPlainHTTPAndCredentials(t *testing.T) {
	var lookedUp int
	deps := singleDependencies{lookup: func(context.Context, string, string) ([]netip.Addr, error) {
		lookedUp++
		return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
	}}
	for _, raw := range []string{"https://user:pass@example.com/file", "https://[2001:db8::1]/file", "https://example.com:65536/file"} {
		if _, err := runSingle(context.Background(), SingleConfig{URL: raw, Authorized: true}, testSingleLimits(), deps); err == nil || lookedUp != 0 {
			t.Fatalf("invalid URL should not resolve or dial: %v", err)
		}
	}
	if _, err := runSingle(context.Background(), SingleConfig{URL: "http://example.com/file", Authorized: true}, testSingleLimits(), deps); err == nil || lookedUp != 1 {
		t.Fatalf("external HTTP should fail at the IPv4 policy check: %v", err)
	}
}

func TestSingleCancellationClosesResponseAndGatewayWatch(t *testing.T) {
	connected, handlerDone := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(handlerDone)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		close(connected)
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	var probes atomic.Int32
	go func() {
		defer close(finished)
		_, _ = runSingle(ctx, SingleConfig{URL: server.URL, Authorized: true,
			GatewayProbe: func(obs context.Context) (time.Duration, error) {
				if probes.Add(1) <= 3 {
					return time.Millisecond, nil
				}
				<-obs.Done()
				return 0, obs.Err()
			}}, testSingleLimits(), singleDependencies{allowLoopback: true})
	}()
	select {
	case <-connected:
	case <-time.After(time.Second):
		t.Fatal("no download request arrived")
	}
	cancel()
	deadline := time.After(500 * time.Millisecond)
	for _, ch := range []chan struct{}{handlerDone, finished} {
		select {
		case <-ch:
		case <-deadline:
			t.Fatal("response or gateway observer remained after stop")
		}
	}
}

func TestSingleCustomLimitAndZeroSafetyCeiling(t *testing.T) {
	for _, tc := range []struct{ limit, effective int }{
		{0, 500}, {1, 1}, {20, 20}, {50, 50}, {500, 500},
	} {
		limits, err := singleLimitsFor(tc.limit)
		if err != nil || limits.bytesPerSec != int64(tc.effective)*125000 ||
			limits.maxBytes != 50<<20 || limits.maxTime != 10*time.Second {
			t.Fatalf("limit=%d, config=%+v, err=%v", tc.limit, limits, err)
		}
		started := time.Now()
		const size = 16000
		read, err := readSingle(context.Background(), bytes.NewReader(make([]byte, size)), limits)
		if err != nil || read != size || time.Since(started) < time.Duration(size)*time.Second/time.Duration(limits.bytesPerSec) {
			t.Fatalf("reading at %d Mbps: bytes=%d, elapsed=%v, err=%v", tc.effective, read, time.Since(started), err)
		}
	}
	for _, limit := range []int{-1, 501} {
		if _, err := singleLimitsFor(limit); err == nil {
			t.Fatalf("accepted invalid limit %d", limit)
		}
	}
}

func TestSingleDownloadMbpsWithNonpositiveElapsed(t *testing.T) {
	for _, elapsed := range []time.Duration{0, -time.Nanosecond} {
		for _, bytes := range []int64{0, 1024} {
			if got := singleDownloadMbps(bytes, elapsed); got != 0 {
				t.Fatalf("%d bytes in %v: got %v, want 0", bytes, elapsed, got)
			}
		}
	}
	if got := singleDownloadMbps(1_000_000, time.Second); got != 8 {
		t.Fatalf("got %v Mbps, want 8", got)
	}
}
