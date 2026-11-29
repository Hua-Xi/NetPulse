package perf

import (
	"context"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoopbackModes(t *testing.T) {
	for _, mode := range []string{"up", "down", "both", "udp"} {
		t.Run(mode, func(t *testing.T) {
			s, e := Listen("127.0.0.1:0")
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			type result struct {
				r Report
				e error
			}
			done := make(chan result, 1)
			go func() { r, e := s.Serve(ctx); done <- result{r, e} }()
			cfg := Config{Target: s.Ticket().Listen, Seconds: 1, Direction: mode}
			if mode == "udp" {
				cfg.Direction = "both"
				cfg.UDP = true
			}
			if _, e := Test(ctx, cfg, strings.Repeat("z", 32)); e == nil {
				t.Fatal("bad token accepted")
			}
			r, e := Test(ctx, cfg, s.Ticket().Token)
			if e != nil {
				t.Fatal(e)
			}
			server := <-done
			if server.e != nil || !reflect.DeepEqual(r, server.r) {
				t.Fatal(server, r)
			}
			for _, v := range []*Direction{r.Up, r.Down} {
				if v != nil && (v.Bytes <= 0 || v.Mbps <= 0 || v.Seconds <= 0 || cfg.UDP && (v.Received == 0 || v.Received > v.Sent)) {
					t.Fatal(v)
				}
			}
			if (r.Up == nil) != (mode == "down") || (r.Down == nil) != (mode == "up") {
				t.Fatal(r)
			}
			if _, e := Test(ctx, cfg, s.Ticket().Token); e == nil {
				t.Fatal("ticket replay")
			}
		})
	}
}
func TestDirectionalLoss(t *testing.T) {
	var m meter
	m.add(1, time.Second, 1200)
	m.add(4, time.Second+16*time.Millisecond, 1200)
	m.add(3, time.Second+16*time.Millisecond, 1200)
	m.add(3, 0, 1200)
	r := combine(Config{UDP: true, Direction: "both"}, local{Sent: 4, Rx: Direction{Received: 2}}, local{Sent: 2, Rx: m.rx})
	if r.Up.Loss != 25 || r.Down.Loss != 0 || r.Up.Reordered != 1 || m.jitter != 0.9375 {
		t.Fatal(r, m.jitter)
	}
}
func TestCancelPeers(t *testing.T) {
	for _, udp := range []bool{false, true} {
		s, e := Listen("127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		parent, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		end := make(chan error, 1)
		go func() { _, e := s.Serve(parent); end <- e }()
		ctx, cancel := context.WithTimeout(parent, 400*time.Millisecond)
		_, e = Test(ctx, Config{Target: s.Ticket().Listen, Seconds: 30, Direction: "both", UDP: udp}, s.Ticket().Token)
		cancel()
		if e == nil {
			t.Fatal("cancel ignored")
		}
		select {
		case <-end:
		case <-time.After(2 * time.Second):
			t.Fatal("server failed to release session")
		}
	}
}
func TestBounds(t *testing.T) {
	if (Config{Seconds: 31, Direction: "up"}).valid() || (Config{Seconds: 0, Direction: "both"}).valid() {
		t.Fatal("duration")
	}
}

func TestEphemeralTicketReservesBothProtocols(t *testing.T) {
	s, e := Listen("127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a, e := net.ResolveUDPAddr("udp", s.Ticket().Listen)
	if e != nil {
		t.Fatal(e)
	}
	// A different local service must not acquire the UDP port after the ticket becomes visible.
	if other, e := net.ListenUDP("udp", a); e == nil {
		other.Close()
		t.Fatal("ticket published without reserving UDP")
	}
	s.Close()
	other, e := net.ListenUDP("udp", a)
	if e != nil {
		t.Fatal("reservation not released", e)
	}
	other.Close()
}
