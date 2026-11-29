package perf

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"netpulse/internal/probeclock"
	"time"
)

func udpPeer(u *net.UDPConn, ip net.IP, cookie []byte) (*net.UDPAddr, error) {
	u.SetReadDeadline(time.Now().Add(2 * time.Second))
	var buf [32]byte
	for {
		n, p, e := u.ReadFromUDP(buf[:])
		if e != nil {
			return nil, e
		}
		if ip.Equal(p.IP) && bytes.Equal(buf[:n], cookie) {
			return p, nil
		}
	}
}

type meter struct {
	seen     [6100]bool
	high     int
	previous time.Duration
	jitter   float64
	rx       Direction
}

func (m *meter) add(seq int, transit time.Duration, n int) {
	if seq < 1 || seq >= len(m.seen) || m.seen[seq] {
		return
	}
	m.seen[seq] = true
	if m.high != 0 {
		d := (transit - m.previous).Abs()
		m.jitter += (float64(d)/1e6 - m.jitter) / 16
	}
	if seq < m.high {
		m.rx.Reordered++
	}
	m.high = max(seq, m.high)
	m.previous = transit
	m.rx.Received++
	m.rx.Bytes += int64(n)
}
func udpRun(ctx context.Context, u *net.UDPConn, peer *net.UDPAddr, cookie []byte, cfg Config, server bool) (local, error) {
	duration := time.Duration(cfg.Seconds) * time.Second
	start := time.Now()
	precise := probeclock.Now()
	deadline := start.Add(duration)
	u.SetDeadline(deadline.Add(300 * time.Millisecond))
	type sent struct {
		n int
		e error
	}
	done := make(chan sent, 1)
	go func() {
		var s sent
		defer func() { done <- s }()
		if !sendSide(cfg, server) {
			return
		}
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		p := make([]byte, 1200)
		copy(p, cookie)
		for time.Now().Before(deadline) {
			select {
			case <-ctx.Done():
				s.e = ctx.Err()
				return
			case <-tick.C:
			}
			binary.BigEndian.PutUint32(p[16:], uint32(s.n+1))
			binary.BigEndian.PutUint64(p[20:], uint64(probeclock.Since(precise)))
			if _, s.e = u.WriteToUDP(p, peer); s.e != nil {
				return
			}
			s.n++
		}
	}()
	var m meter
	var b [1500]byte
	var err error
	for {
		n, p, e := u.ReadFromUDP(b[:])
		if e != nil {
			if ne, ok := e.(net.Error); !ok || !ne.Timeout() {
				err = e
			}
			break
		}
		if n != 1200 || !p.IP.Equal(peer.IP) || p.Port != peer.Port || !bytes.Equal(b[:16], cookie) {
			continue
		}
		stamp := binary.BigEndian.Uint64(b[20:])
		if stamp > uint64(31*time.Second) {
			continue
		}
		m.add(int(binary.BigEndian.Uint32(b[16:])), probeclock.Since(precise)-time.Duration(stamp), n)
	}
	s := <-done
	m.rx.Jitter = round(m.jitter)
	m.rx.Seconds = duration.Seconds()
	m.rx.Mbps = round(float64(m.rx.Bytes) * 8 / m.rx.Seconds / 1e6)
	if err == nil {
		err = s.e
	}
	return local{s.n, m.rx}, err
}
