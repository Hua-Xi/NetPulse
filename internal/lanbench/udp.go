// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"encoding/binary"
	"math"
	"net"
	"net/netip"
	"time"
)

type udpStats struct {
	seen                         []bool
	received, highest, reordered uint32
	lastSent                     int64
	lastArrived                  time.Time
	jitter                       float64
}

func newUDP(p frame) *udpStats {
	// Use wide arithmetic for the 30-second, 100 Mbps phase on 32-bit devices.
	nominalPackets := int64(p.Seconds) * int64(p.Mbps) * 1_000_000 / (packetSize * 8)
	return &udpStats{seen: make([]bool, nominalPackets+1024)}
}

func (u *udpStats) add(seq uint32, sent int64, arrived time.Time) {
	if seq == 0 || uint64(seq) >= uint64(len(u.seen)) || u.seen[seq] || sent < 0 || sent > int64(time.Minute) {
		return
	}
	u.seen[seq] = true
	u.received++
	if seq < u.highest {
		u.reordered++
	} else {
		u.highest = seq
	}
	if !u.lastArrived.IsZero() {
		d := math.Abs(float64(int64(arrived.Sub(u.lastArrived)) - (sent - u.lastSent)))
		u.jitter += (d - u.jitter) / 16
	}
	u.lastSent, u.lastArrived = sent, arrived
}

func (u *udpStats) result(sent uint32, seconds int) UDPReading {
	received := u.received
	if sent < received {
		received = sent
	}
	bytes := uint64(received) * packetSize
	return UDPReading{
		Reading: Reading{Bytes: bytes, Seconds: float64(seconds), Average: mbps(bytes, float64(seconds))},
		Sent:    sent, Received: received, Loss: 100 * float64(sent-received) / float64(sent),
		Jitter: u.jitter / float64(time.Millisecond), Reordered: u.reordered,
	}
}

func sendUDP(ctx context.Context, dest netip.AddrPort, source net.IP, phase frame, key [16]byte, progress func(Reading)) (uint32, error) {
	c, err := net.DialUDP("udp4", &net.UDPAddr{IP: source}, net.UDPAddrFromAddrPort(dest))
	if err != nil {
		return 0, err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	start := time.Now()
	_ = c.SetWriteDeadline(start.Add(time.Duration(phase.Seconds) * time.Second))
	nextSample := start.Add(samplePeriod)
	packet := make([]byte, packetSize)
	copy(packet, key[:])
	var sent, sample uint32
	lastSample := start
	// One wake-up per millisecond. Pace by cumulative packet count and cap
	// catch-up to one tick so a scheduler stall never sends a large burst.
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return sent, ctx.Err()
		case <-tick.C:
			now := time.Now()
			elapsed := now.Sub(start)
			if elapsed >= time.Duration(phase.Seconds)*time.Second {
				return sent, nil
			}
			expected := uint32(elapsed.Nanoseconds() * int64(phase.Mbps) / (packetSize * 8 * 1000))
			budget := uint32((phase.Mbps*1000 + packetSize*8 - 1) / (packetSize * 8))
			for burst := uint32(0); sent < expected && burst < budget; burst++ {
				binary.BigEndian.PutUint32(packet[16:20], sent+1)
				binary.BigEndian.PutUint64(packet[20:packetHeader], uint64(time.Since(start)))
				if _, err := c.Write(packet); err != nil {
					return sent, err
				}
				sent++
			}
			if !now.Before(nextSample) {
				progress(Reading{Average: mbps(uint64(sent-sample)*packetSize, now.Sub(lastSample).Seconds()), Seconds: elapsed.Seconds()})
				lastSample, sample = now, sent
				nextSample = now.Add(samplePeriod)
			}
		}
	}
}

func mbps(bytes uint64, seconds float64) float64 { return float64(bytes) * 8 / 1e6 / seconds }
