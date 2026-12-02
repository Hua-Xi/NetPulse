package perf

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestCooperatingTCP(t *testing.T) {
	for _, mode := range []string{"up", "down", "both"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			s, err := ListenLimited("127.0.0.1:0", 2)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			ctx, stop := context.WithTimeout(context.Background(), 6*time.Second)
			defer stop()
			done := make(chan error, 1)
			go func() { _, err := s.Serve(ctx); done <- err }()
			cfg := Config{Target: s.Ticket().Listen, Seconds: 1, RateMbps: 4, Direction: mode}
			if _, err := Test(ctx, cfg, strings.Repeat("0", 32)); err == nil {
				t.Fatal("wrong ticket accepted")
			}
			r, err := Test(ctx, cfg, s.Ticket().Token)
			if err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if (r.Up == nil) != (mode == "down") || (r.Down == nil) != (mode == "up") {
				t.Fatal(r)
			}
			for _, v := range []*Direction{r.Up, r.Down} {
				if v != nil && (v.Bytes < 1 || v.Mbps <= 0 || v.Mbps > 2.25) {
					t.Fatal(*v)
				}
			}
			if _, err := Test(ctx, cfg, s.Ticket().Token); err == nil {
				t.Fatal("replayed ticket")
			}
		})
	}
}
func TestCloseInterruptsActiveAndIdle(t *testing.T) {
	for _, active := range []bool{false, true} {
		s, err := Listen("127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); s.Serve(context.Background()) }()
		if active {
			c, err := net.Dial("tcp", s.Ticket().Listen)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if err = send(c, hello{Token: s.Ticket().Token, Config: Config{Seconds: 30, Direction: "up"}}); err != nil {
				t.Fatal(err)
			}
			var a accept
			if err = read(c, &a); err != nil || !a.OK {
				t.Fatalf("%v %+v", err, a)
			}
		}
		s.Close()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("close did not release session")
		}
	}
}
func TestBoundsAndCancellation(t *testing.T) {
	if (Config{Seconds: 31, Direction: "both"}).valid() || (Config{Seconds: 1, Direction: "up", RateMbps: 501}).valid() {
		t.Fatal("bad bounds")
	}
	if s, err := Listen("0.0.0.0:0"); err == nil {
		s.Close()
		t.Fatal("unexpected wildcard bind")
	}
	if _, err := Test(context.Background(), Config{Target: "203.0.113.2:70", Seconds: 1, Direction: "up"}, strings.Repeat("a", 32)); err == nil {
		t.Fatal("not a LAN target")
	}
	s, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, done := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer done()
	ended := make(chan error, 1)
	go func() { _, err := s.Serve(context.Background()); ended <- err }()
	if _, err = Test(ctx, Config{Target: s.Ticket().Listen, Seconds: 30, Direction: "both", RateMbps: 2}, s.Ticket().Token); err == nil {
		t.Fatal("cancel lost")
	}
	select {
	case <-ended:
	case <-time.After(time.Second):
		t.Fatal("peer not released")
	}
}

func TestLegacyBufferedFramesDoNotInflateRateOrHang(t *testing.T) {
	t.Parallel()
	receiver, peer := net.Pipe()
	defer receiver.Close()
	defer peer.Close()
	deadline := time.Now().Add(4 * time.Second)
	receiver.SetDeadline(deadline)
	peer.SetDeadline(deadline)
	peerDone := make(chan error, 1)
	go func() {
		// The receive-only side ends its own send stream immediately.
		var end [2]byte
		if _, err := io.ReadFull(peer, end[:]); err != nil {
			peerDone <- err
			return
		}
		frame := make([]byte, 32768+2)
		binary.BigEndian.PutUint16(frame, 32768)
		for i := 0; i < 60; i++ {
			if _, err := peer.Write(frame); err != nil {
				peerDone <- err
				return
			}
		}
		_, err := peer.Write(end[:])
		peerDone <- err
	}()
	r, err := tcpRun(context.Background(), receiver, Config{Direction: "up", Seconds: 1, RateMbps: 1}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-peerDone; err != nil {
		t.Fatal(err)
	}
	if r.Rx.Bytes <= 0 || r.Rx.Bytes > 125000 || r.Rx.Mbps > 1.001 {
		t.Fatalf("old peer backlog counted outside the measurement window: %+v", r.Rx)
	}
}
