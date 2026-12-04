// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func newReceiver(t *testing.T) *Receiver {
	t.Helper()
	r, err := StartReceiver("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}

func waitWire(t *testing.T, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(450 * time.Millisecond)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatal("会话资源未在 500 ms 内回收")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestPairingAndFourPortAllocation(t *testing.T) {
	occupied, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", DefaultPort))
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	r := newReceiver(t)
	st := r.Status()
	if !st.Active || st.Busy || !validCode(st.Code) || len(st.Ports) != 4 || st.Ports[0] != DefaultPort+1 {
		t.Fatalf("receiver status %+v", st)
	}
	ctx := context.Background()
	for _, bad := range []string{"8.8.8.8:37932", "127.0.0.1:443", "localhost:37932", "[::1]:37932"} {
		if _, err = pairedEndpoint(bad); err == nil {
			t.Fatalf("untrusted endpoint accepted: %q", bad)
		}
	}
	wrong := "0000"
	if wrong == st.Code {
		wrong = "0001"
	}
	if s, err := OpenSession(ctx, st.Address, wrong, ""); err == nil || s != nil || r.Status().Busy {
		t.Fatalf("wrong code accepted: %v", err)
	}
	s, err := OpenSession(ctx, st.Address, st.Code, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if !r.Status().Busy {
		t.Fatal("expected active pairing")
	}
	if _, err := OpenSession(ctx, st.Address, st.Code, ""); err == nil || !strings.Contains(err.Error(), "另一组") {
		t.Fatalf("second pairing should be refused: %v", err)
	}
	for i := range s.ports {
		if s.ports[i] != st.Ports[i] {
			t.Fatalf("wrong port list %v", s.ports)
		}
	}
}

func TestPairedTrafficAndCancellationReleasesSockets(t *testing.T) {
	r := newReceiver(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := r.Status()
	s, err := OpenSession(ctx, st.Address, st.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ports := make(map[int]bool)
	for i := 0; i < 20; i++ {
		dialCtx, stop := context.WithTimeout(ctx, 100*time.Millisecond)
		closer, err := s.Hold(dialCtx)
		stop()
		if err != nil {
			t.Fatal(err)
		}
		ports[closer.(*trackedConn).RemoteAddr().(*net.TCPAddr).Port] = true
	}
	if len(ports) != portCount {
		t.Fatalf("held connections not spread across all ports: %v", ports)
	}
	r.mu.Lock()
	holds := r.peer.holds
	r.mu.Unlock()
	if holds != 20 {
		t.Fatalf("per-operation cancellation dropped a held socket: %d", holds)
	}

	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if duration, err := s.Probe(ctx); err != nil || duration <= 0 {
				t.Errorf("paired TCP probe: %v, %v", duration, err)
			}
		}()
		go func() {
			defer wg.Done()
			if duration, err := s.Echo(ctx); err != nil || duration <= 0 {
				t.Errorf("paired UDP echo: %v, %v", duration, err)
			}
		}()
	}
	wg.Wait()
	for _, download := range []bool{false, true} {
		if err := s.Burst(ctx, download, 128*1024, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Burst(ctx, true, maxBurst+1, 0); err == nil {
		t.Fatal("out-of-range burst admitted")
	}
	cancel()
	waitWire(t, func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.peer == nil && len(r.sockets) == 0
	})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Probe(context.Background()); err == nil {
		t.Fatal("expired session sent a new connection")
	}
}

func TestOnlyAuthenticatedWorkersAndIdleReceiver(t *testing.T) {
	r, err := startReceiver("127.0.0.1", 150*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	st := r.Status()
	c, err := net.Dial("tcp4", st.Address)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(100 * time.Millisecond))
	bad := prefix + string(opHold) + strings.Repeat("x", keySize)
	if _, err := io.WriteString(c, bad); err != nil {
		t.Fatal(err)
	}
	var reply [1]byte
	if _, err := io.ReadFull(c, reply[:]); err != nil || reply[0] != wireDenied {
		t.Fatalf("unauthenticated TCP worker handling: %v, %v", reply, err)
	}
	u, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(netip.MustParseAddrPort(st.Address)))
	if err != nil {
		t.Fatal(err)
	}
	defer u.Close()
	u.SetDeadline(time.Now().Add(45 * time.Millisecond))
	var frame [udpSize]byte
	copy(frame[:], prefix)
	frame[len(prefix)] = opEcho
	if _, err := u.Write(frame[:]); err != nil {
		t.Fatal(err)
	}
	if n, err := u.Read(frame[:]); err == nil || n != 0 {
		t.Fatalf("unauthenticated datagram got a response: %v, %v", n, err)
	}
	waitWire(t, func() bool { return !r.Status().Active })
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	for _, port := range st.Ports {
		ip := netip.MustParseAddr("127.0.0.1")
		addr := netip.AddrPortFrom(ip, port)
		u, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(addr))
		if err != nil {
			t.Fatalf("UDP listener left open: %v", err)
		}
		u.Close()
	}
}

func TestPairedBurstPacesBothSenders(t *testing.T) {
	r := newReceiver(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addr := r.Status()
	session, err := OpenSession(ctx, addr.Address, addr.Code, "")
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, down := range []bool{false, true} {
		started := time.Now()
		if err := session.Burst(ctx, down, 16*1024, 128*1024); err != nil {
			t.Fatalf("paced transfer (download=%v): %v", down, err)
		}
		if elapsed := time.Since(started); elapsed < 125*time.Millisecond {
			t.Fatalf("sender ran ahead of the limit: %v (download=%v)", elapsed, down)
		}
	}
}
