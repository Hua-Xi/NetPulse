package ping

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestValidation(t *testing.T) {
	base := Config{Target: "127.0.0.1", Protocol: "icmp"}
	if err := Validate(base); err != nil {
		t.Fatal(err)
	}
	cases := []Config{{Target: ""}, {Target: "127.0.0.1", Count: -1}, {Target: "127.0.0.1", Count: 100001}, {Target: "127.0.0.1", IntervalMS: 49}, {Target: "127.0.0.1", IntervalMS: 60001}, {Target: "127.0.0.1", TimeoutMS: 5001}, {Target: "127.0.0.1", Size: 65501}, {Target: "127.0.0.1", TTL: 256}, {Target: "127.0.0.1", TOS: -1}, {Target: "127.0.0.1", Source: "not-an-ip"}, {Target: "127.0.0.1", Protocol: "tcp", DF: true}, {Target: "https://x", Protocol: "icmp"}, {Target: "ftp://x", Protocol: "http"}, {Target: "http://user:secret@x", Protocol: "http"}, {Target: "127.0.0.1", Protocol: "dns", DNSType: "BAD"}, {Target: "127.0.0.1", FallbackPorts: []int{-1}}}
	for i, c := range cases {
		if err := Validate(c); err == nil {
			t.Errorf("case%d accepted %+v", i, c)
		}
	}
}

func TestStatsAndP95(t *testing.T) {
	var s Stats
	for _, p := range []Sample{{Status: "success", RTTMs: 10}, {Status: "timeout"}, {Status: "success", RTTMs: 20}, {Status: "success", RTTMs: 30}, {Status: "cancelled"}} {
		s.Update(p)
	}
	if s.Sent != 4 || s.Received != 3 || s.Lost != 1 || s.LossPct != 25 || s.AvgMs != 20 || s.JitterMs != 10 || s.P95Ms != 30 {
		t.Fatalf("unexpected statistics %+v", s)
	}
	for i := 0; i < 5000; i++ {
		s.Update(Sample{Status: "success", RTTMs: float64(i)})
	}
	if len(s.recent) != 4096 {
		t.Fatal("percentile retention is unbounded")
	}
}

func TestTCPAndHTTPLoopback(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("netpulse healthy keyword"))
	}))
	defer server.Close()
	host, p, _ := net.SplitHostPort(server.Listener.Addr().String())
	port, _ := strconv.Atoi(p)
	s := Probe(context.Background(), Config{Target: host, Protocol: "tcp", Port: port}, 1)
	if s.Status != "success" || !s.Responded {
		t.Fatalf("TCP failed %+v", s)
	}
	s = Probe(context.Background(), Config{Target: server.URL, Protocol: "http", Keyword: "keyword"}, 2)
	if s.Status != "success" || s.HTTPStatus != 503 || s.KeywordMatched == nil || !*s.KeywordMatched || s.TotalMs < s.TCPMs {
		t.Fatalf("HTTP metadata %+v", s)
	}
	// HTTP reachability and application status are independent; 503 remains visible.
	if s.HTTPStatus == 200 {
		t.Fatal("server status was hidden")
	}
}

func TestHTTPDoesNotFollowRedirect(t *testing.T) {
	var followed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/secret" {
			followed.Store(true)
		}
		http.Redirect(w, r, "/secret", 302)
	}))
	defer server.Close()
	s := Probe(context.Background(), Config{Target: server.URL, Protocol: "http"}, 1)
	if s.Status != "success" || s.HTTPStatus != 302 || followed.Load() {
		t.Fatalf("unexpected redirect %+v", s)
	}
}

func TestUDPLoopback(t *testing.T) {
	server, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		b := make([]byte, 4096)
		n, a, e := server.ReadFrom(b)
		if e == nil {
			_, _ = server.WriteTo(b[:n], a)
		}
	}()
	host, p, _ := net.SplitHostPort(server.LocalAddr().String())
	port, _ := strconv.Atoi(p)
	s := Probe(context.Background(), Config{Target: host, Protocol: "udp", Port: port, UDPPayload: "hello", Source: "127.0.0.1"}, 1)
	if s.Status != "success" || len(s.Answers) != 1 {
		t.Fatalf("UDP %+v", s)
	}
	<-done
}

func TestDNSUsesRequestedServer(t *testing.T) {
	server, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	go func() {
		for {
			b := make([]byte, 4096)
			n, a, e := server.ReadFrom(b)
			if e != nil {
				return
			}
			if n < 17 {
				continue
			}
			q := 12
			for q < n && b[q] != 0 {
				q += int(b[q]) + 1
			}
			q += 5
			if q > n {
				continue
			}
			response := append([]byte(nil), b[:q]...)
			binary.BigEndian.PutUint16(response[2:4], 0x8180)
			binary.BigEndian.PutUint16(response[6:8], 1)
			binary.BigEndian.PutUint16(response[8:10], 0)
			binary.BigEndian.PutUint16(response[10:12], 0)
			response = append(response, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 42)
			_, _ = server.WriteTo(response, a)
		}
	}()
	host, p, _ := net.SplitHostPort(server.LocalAddr().String())
	port, _ := strconv.Atoi(p)
	s := Probe(context.Background(), Config{Target: host, Protocol: "dns", Port: port, DNSName: "only-in-test.invalid", DNSType: "A"}, 1)
	if s.Status != "success" || len(s.Answers) != 1 || s.Answers[0] != "127.0.0.42" {
		t.Fatalf("DNS %+v", s)
	}
}

func TestRunOverlapsTimeoutsAndCancels(t *testing.T) {
	var concurrent, maxConcurrent atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		active := concurrent.Add(1)
		defer concurrent.Add(-1)
		for old := maxConcurrent.Load(); active > old; old = maxConcurrent.Load() {
			if maxConcurrent.CompareAndSwap(old, active) {
				break
			}
		}
		select {
		case <-r.Context().Done():
		case <-time.After(250 * time.Millisecond):
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer server.Close()
	start := time.Now()
	received := 0
	err := Run(context.Background(), Config{Target: server.URL, Protocol: "http", Count: 4, IntervalMS: 50, TimeoutMS: 1000}, func(_ Sample, _ Stats) { received++ })
	if err != nil || received != 4 || maxConcurrent.Load() < 3 || time.Since(start) > 900*time.Millisecond {
		t.Fatalf("scheduler serialized probes: count%d max%d elapsed%s err%v", received, maxConcurrent.Load(), time.Since(start), err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, Config{Target: server.URL, Protocol: "http", IntervalMS: 50, TimeoutMS: 1000}, nil)
	}()
	time.Sleep(80 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancel did not drain workers")
	}
}

func TestPreCancelledProbe(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	s := Probe(ctx, Config{Target: "127.0.0.1"}, 1)
	if s.Status != "cancelled" {
		t.Fatalf("%+v", s)
	}
}

func TestHTTPKeywordIsMemoryBounded(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", (1<<20)+128) + "needle"))
	}))
	defer server.Close()
	s := Probe(context.Background(), Config{Target: server.URL, Protocol: "http", Keyword: "needle"}, 1)
	if s.Status != "success" || !s.BodyTruncated || s.KeywordMatched == nil || *s.KeywordMatched || s.Error == "" {
		t.Fatalf("unbounded/ambiguous keyword check %+v", s)
	}
}

func TestInFlightCapAndDrain(t *testing.T) {
	var active, maxActive atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maxActive.Load(); n > old; old = maxActive.Load() {
			if maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 1850*time.Millisecond)
	defer cancel()
	err := Run(ctx, Config{Target: server.URL, Protocol: "http", IntervalMS: 50, TimeoutMS: 5000}, nil)
	if !errors.Is(err, context.DeadlineExceeded) || maxActive.Load() > MaxInFlight {
		t.Fatalf("inflight cap max%d err%v", maxActive.Load(), err)
	}
	deadline := time.Now().Add(time.Second)
	for active.Load() != 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if active.Load() != 0 {
		t.Fatal("request goroutines survived cancellation")
	}
}

func TestSchedulerSupportsHundredUnresolvedProbes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	var active, maxActive atomic.Int32
	hundred := make(chan struct{})
	go func() {
		select {
		case <-hundred:
			cancel()
		case <-ctx.Done():
		}
	}()
	err := runResolved(ctx, Config{Target: "127.0.0.1", Protocol: "icmp", Count: 100, IntervalMS: 50, TimeoutMS: 5000}.Normalize(), nil, func(ctx context.Context, c Config, seq int) Sample {
		n := active.Add(1)
		defer active.Add(-1)
		for old := maxActive.Load(); n > old; old = maxActive.Load() {
			if maxActive.CompareAndSwap(old, n) {
				break
			}
		}
		if n == 100 {
			close(hundred)
		}
		<-ctx.Done()
		return Sample{Seq: seq, Protocol: c.Protocol, Status: "cancelled"}
	})
	if !errors.Is(err, context.Canceled) || maxActive.Load() != 100 || active.Load() != 0 {
		t.Fatalf("scheduler did not sustain 100 pending probes at 50ms: peak%d remaining%d err%v", maxActive.Load(), active.Load(), err)
	}
}

func TestTCPFallbackPreservesICMPLoss(t *testing.T) {
	c := Config{Target: "127.0.0.1", Protocol: "icmp", Count: 5, IntervalMS: 50, AutoTCPFallback: true}.Normalize()
	fallbacks := 0
	err := runResolved(context.Background(), c, func(s Sample, stats Stats) {
		if s.Protocol != "icmp" || s.Status != "timeout" || stats.Received != 0 || stats.LossPct != 100 {
			t.Errorf("fallback hid ICMP loss: sample=%+v stats=%+v", s, stats)
		}
		if s.Fallback {
			fallbacks++
			if s.FallbackPort != 80 || s.FallbackStatus != "success" || s.FallbackRTTMs != 1.23 {
				t.Errorf("bad auxiliary evidence %+v", s)
			}
		}
	}, func(_ context.Context, c Config, seq int) Sample {
		if c.Protocol == "tcp" {
			return Sample{Seq: seq, Protocol: "tcp", Status: "success", RTTMs: 1.23}
		}
		return Sample{Seq: seq, Protocol: "icmp", Status: "timeout", Error: "ICMP timeout"}
	})
	if err != nil || fallbacks != 2 {
		t.Fatalf("fallbacks=%d err=%v", fallbacks, err)
	}
}

func TestHTTPPerProbeDNSAndWallTiming(t *testing.T) {
	dns, e := net.ListenPacket("udp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	var calls atomic.Int32
	var replies sync.WaitGroup
	dnsDone := make(chan struct{})
	go func() {
		defer close(dnsDone)
		for {
			b := make([]byte, 4096)
			n, a, e := dns.ReadFrom(b)
			if e != nil {
				return
			}
			calls.Add(1)
			replies.Add(1)
			go func(b []byte, a net.Addr) {
				defer replies.Done()
				if len(b) < 17 {
					return
				}
				q := 12
				for q < len(b) && b[q] != 0 {
					q += int(b[q]) + 1
				}
				q++
				if q+4 > len(b) {
					return
				}
				kind := binary.BigEndian.Uint16(b[q : q+2])
				q += 4
				response := append([]byte(nil), b[:q]...)
				binary.BigEndian.PutUint16(response[2:4], 0x8180)
				binary.BigEndian.PutUint16(response[6:8], 0)
				binary.BigEndian.PutUint16(response[8:10], 0)
				binary.BigEndian.PutUint16(response[10:12], 0)
				if kind == 1 {
					binary.BigEndian.PutUint16(response[6:8], 1)
					response = append(response, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
				}
				time.Sleep(40 * time.Millisecond)
				_, _ = dns.WriteTo(response, a)
			}(append([]byte(nil), b[:n]...), a)
		}
	}()
	defer func() { _ = dns.Close(); <-dnsDone; replies.Wait() }()
	oldResolver := net.DefaultResolver
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, dns.LocalAddr().String())
	}}
	defer func() { net.DefaultResolver = oldResolver }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(30 * time.Millisecond)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	config := Config{Target: strings.Replace(server.URL, "127.0.0.1", "fresh.invalid", 1), Protocol: "http", Address: "192.0.2.1", resolveMS: 60000, TimeoutMS: 1000}
	for i := 1; i <= 2; i++ {
		before := calls.Load()
		start := time.Now()
		s := Probe(context.Background(), config, i)
		wall := float64(time.Since(start)) / float64(time.Millisecond)
		if s.Status != "success" || s.Address != "127.0.0.1" || calls.Load() <= before || s.DNSMs < 25 || s.DNSMs > 900 || s.TotalMs < s.DNSMs+20 || s.TotalMs > wall+5 || wall-s.TotalMs > 25 || s.TTFBMs > s.TotalMs+1 {
			t.Fatalf("per-probe DNS/timing invalid: sample=%+v wall=%.2f callsbefore%d after%d", s, wall, before, calls.Load())
		}
	}
}
