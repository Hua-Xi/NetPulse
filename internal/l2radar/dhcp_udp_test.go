package l2radar

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func loopSocket(t *testing.T) *net.UDPConn {
	t.Helper()
	s, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	return s
}
func TestPureUDPOffers(t *testing.T) {
	srv, cl := loopSocket(t), loopSocket(t)
	mac, _ := net.ParseMAC("02:11:22:33:44:55")
	done := make(chan bool, 1)
	go func() {
		var b [2048]byte
		srv.SetReadDeadline(time.Now().Add(time.Second))
		n, peer, e := srv.ReadFromUDP(b[:])
		if e != nil || n != 300 || b[0] != 1 || b[242] != 1 {
			done <- false
			return
		}
		p := b[:n]
		p[0] = 2
		copy(p[16:], []byte{192, 0, 2, 30})
		copy(p[240:], []byte{53, 1, 2, 54, 4, 192, 0, 2, 1, 255})
		for _, id := range []byte{1, 1, 2} {
			p[248] = id
			srv.WriteToUDP(p, peer)
		}
		p[4] ^= 1
		p[248] = 3
		srv.WriteToUDP(p, peer)
		done <- true
	}()
	r, e := probeOffers(context.Background(), cl, srv.LocalAddr().(*net.UDPAddr), mac, 300*time.Millisecond)
	if !<-done || e != nil || len(r.Offers) != 2 || len(r.Alerts) == 0 || r.Offers[0].MAC != "" || r.Offers[0].Vendor != "" {
		t.Fatal(r, e)
	}
}
func TestPureUDPCancel(t *testing.T) {
	srv, cl := loopSocket(t), loopSocket(t)
	ctx, stop := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer stop()
	_, e := probeOffers(ctx, cl, srv.LocalAddr().(*net.UDPAddr), []byte{2, 3, 4, 5, 6, 7}, 10*time.Second)
	if !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
	if _, e := ProbeUDP(context.Background(), 0, 5); e == nil {
		t.Fatal("invalid interface")
	}
}
