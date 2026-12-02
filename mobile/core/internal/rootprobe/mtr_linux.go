//go:build linux

package rootprobe

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

type Hop struct {
	TTL       int     `json:"ttl"`
	Address   string  `json:"address"`
	Sent      int     `json:"sent"`
	Received  int     `json:"received"`
	AverageMS float64 `json:"averageMs"`
}

func trace(ctx context.Context, q Request) ([]Hop, error) {
	target, err := netip.ParseAddr(q.Target)
	if err != nil || !target.Is4() || !target.IsGlobalUnicast() {
		return nil, errors.New("请输入用于追踪的 IPv4 地址")
	}
	if q.Sweeps < 1 || q.Sweeps > 3 || q.MaxHops < 1 || q.MaxHops > 32 {
		return nil, errors.New("请选择 1–3 轮和 1–32 跳")
	}
	nic, err := net.InterfaceByName(q.Adapter)
	if err != nil {
		return nil, errors.New("请选择用于 MTR 的网卡")
	}
	source, err := linkSource(nic, q.Source)
	if err != nil {
		return nil, err
	}
	cfg := net.ListenConfig{Control: bindNIC(nic.Name, false)}
	raw, err := cfg.ListenPacket(ctx, "ip4:icmp", source.Addr().String())
	if err != nil {
		return nil, err
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	packet := ipv4.NewPacketConn(raw)
	var nonce [2]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	id := int(be.Uint16(nonce[:]))
	hops := make([]Hop, q.MaxHops)
	b := make([]byte, 1550)
	last := q.MaxHops
	for round := 0; round < q.Sweeps; round++ {
		for ttl := 1; ttl <= last; ttl++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			h := &hops[ttl-1]
			h.TTL = ttl
			h.Sent++
			seq := round*32 + ttl
			echo := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: id, Seq: seq, Data: []byte("NetPulse")}}
			payload, err := echo.Marshal(nil)
			if err != nil {
				return nil, err
			}
			if err := packet.SetTTL(ttl); err != nil {
				return nil, err
			}
			start := time.Now()
			if err := raw.SetDeadline(start.Add(400 * time.Millisecond)); err != nil {
				return nil, err
			}
			if _, err := raw.WriteTo(payload, &net.IPAddr{IP: target.AsSlice()}); err != nil {
				return nil, err
			}
			for {
				n, from, err := raw.ReadFrom(b)
				if err != nil {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
						break
					}
					return nil, err
				}
				if !matchingICMP(b[:n], id, seq, target) {
					continue
				}
				if b[0] == byte(ipv4.ICMPTypeEchoReply) && from.String() != target.String() {
					continue
				}
				h.Received++
				h.Address = from.String()
				h.AverageMS += float64(time.Since(start).Microseconds()) / 1000
				if h.Address == target.String() {
					last = ttl
				}
				break
			}
		}
	}
	for i := range hops[:last] {
		if h := &hops[i]; h.Received > 0 {
			h.AverageMS /= float64(h.Received)
		}
	}
	return hops[:last], nil
}

func matchingICMP(b []byte, id, seq int, target netip.Addr) bool {
	m, err := icmp.ParseMessage(1, b)
	if err != nil {
		return false
	}
	var quote []byte
	switch body := m.Body.(type) {
	case *icmp.Echo:
		return m.Type == ipv4.ICMPTypeEchoReply && body.ID == id && body.Seq == seq
	case *icmp.TimeExceeded:
		quote = body.Data
	case *icmp.DstUnreach:
		quote = body.Data
	default:
		return false
	}
	if len(quote) < 28 || quote[0]>>4 != 4 || quote[9] != 1 || target != netip.AddrFrom4([4]byte(quote[16:20])) {
		return false
	}
	offset := int(quote[0]&15) * 4
	return offset >= 20 && len(quote) >= offset+8 && quote[offset] == 8 &&
		int(be.Uint16(quote[offset+4:])) == id && int(be.Uint16(quote[offset+6:])) == seq
}
