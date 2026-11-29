package cctv

import (
	"encoding/binary"
	"math"
	"time"
)

type Metrics struct {
	Packets         int      `json:"packets"`
	Missing         int      `json:"missing"`
	Gaps            int      `json:"gaps"`
	Reordered       int      `json:"reordered"`
	Loss            float64  `json:"lossPercent"`
	FPS             float64  `json:"fps"`
	Mbps            float64  `json:"mbps"`
	Jitter          float64  `json:"jitterMs"`
	PacketVariation float64  `json:"packetVariationMs"`
	Keyframes       int      `json:"keyframes"`
	KeyInterval     *float64 `json:"keyIntervalMs"`
	KeyJitter       *float64 `json:"keyJitterMs"`
	Seconds         float64  `json:"seconds"`
}
type samples struct {
	codec                                                  string
	pt                                                     byte
	clock                                                  int
	ssrc                                                   uint32
	low, high                                              int64
	seq                                                    map[int64]bool
	frames, keys                                           map[uint32]bool
	bytes                                                  int64
	last, keyTime                                          time.Time
	lastStamp                                              uint32
	jitter, interval, variation, keySum, keyDelta, prevKey float64
	m                                                      Metrics
}

func round(x float64) float64 { return math.Round(x*1000) / 1000 }
func newSamples(t Track) *samples {
	return &samples{codec: t.Codec, pt: byte(t.Payload), clock: t.Clock, seq: map[int64]bool{}, frames: map[uint32]bool{}, keys: map[uint32]bool{}}
}
func isKey(p []byte, codec string) bool {
	if len(p) == 0 {
		return false
	}
	if codec == "H264" {
		switch p[0] & 31 {
		case 5:
			return true
		case 28, 29:
			return len(p) >= 2 && p[1]&0x80 != 0 && p[1]&31 == 5
		case 24:
			p = p[1:]
		default:
			return false
		}
		for len(p) >= 2 {
			n := int(binary.BigEndian.Uint16(p))
			p = p[2:]
			if n == 0 || n > len(p) {
				return false
			}
			if p[0]&31 == 5 {
				return true
			}
			p = p[n:]
		}
		return false
	}
	if codec != "H265" || len(p) < 2 {
		return false
	}
	key := func(n byte) bool { return n >= 16 && n <= 21 }
	n := p[0] >> 1 & 63
	if key(n) {
		return true
	}
	if n == 49 {
		return len(p) >= 3 && p[2]&128 != 0 && key(p[2]&63)
	}
	if n == 48 {
		p = p[2:]
		for len(p) >= 2 {
			l := int(binary.BigEndian.Uint16(p))
			p = p[2:]
			if l < 2 || l > len(p) {
				return false
			}
			if key(p[0] >> 1 & 63) {
				return true
			}
			p = p[l:]
		}
	}
	return false
}
func (s *samples) add(p []byte, now time.Time) {
	if len(p) < 12 || p[0]>>6 != 2 || p[1]&127 != s.pt || len(s.seq) >= 250000 {
		return
	}
	off := 12 + int(p[0]&15)*4
	if off > len(p) {
		return
	}
	if p[0]&16 != 0 {
		if len(p) < off+4 {
			return
		}
		off += 4 + 4*int(binary.BigEndian.Uint16(p[off+2:]))
	}
	end := len(p)
	if p[0]&32 != 0 {
		pad := int(p[end-1])
		if pad == 0 {
			return
		}
		end -= pad
	}
	if off >= end {
		return
	}
	seq := binary.BigEndian.Uint16(p[2:])
	stamp := binary.BigEndian.Uint32(p[4:])
	ssrc := binary.BigEndian.Uint32(p[8:])
	x := int64(seq)
	if len(s.seq) == 0 {
		s.ssrc = ssrc
		s.low = x
		s.high = x
	} else {
		if ssrc != s.ssrc {
			return
		}
		x = s.high + int64(int16(seq-uint16(s.high)))
		if s.seq[x] {
			return
		}
		if x < s.high {
			s.m.Reordered++
		}
		s.low = min(s.low, x)
		s.high = max(s.high, x)
		gap := float64(now.Sub(s.last)) / 1e6
		d := math.Abs(gap - float64(int32(stamp-s.lastStamp))*1000/float64(s.clock))
		s.jitter += (d - s.jitter) / 16
		if len(s.seq) > 1 {
			s.variation += math.Abs(gap - s.interval)
		}
		s.interval = gap
	}
	s.seq[x] = true
	s.bytes += int64(len(p))
	s.lastStamp = stamp
	s.last = now
	if p[1]&128 != 0 {
		s.frames[stamp] = true
	}
	if !s.keys[stamp] && isKey(p[off:end], s.codec) {
		if !s.keyTime.IsZero() {
			delta := float64(now.Sub(s.keyTime)) / 1e6
			s.keySum += delta
			if len(s.keys) > 1 {
				s.keyDelta += math.Abs(delta - s.prevKey)
			}
			s.prevKey = delta
		}
		s.keyTime = now
		s.keys[stamp] = true
	}
}
func (s *samples) finish(d time.Duration) Metrics {
	m := s.m
	m.Seconds = round(d.Seconds())
	m.Packets = len(s.seq)
	if m.Packets == 0 || d <= 0 {
		return m
	}
	expected := int(s.high - s.low + 1)
	m.Missing = expected - m.Packets
	for n := range s.seq {
		if n != s.low && !s.seq[n-1] {
			m.Gaps++
		}
	}
	m.Loss = round(100 * float64(m.Missing) / float64(expected))
	m.FPS = round(float64(len(s.frames)) / d.Seconds())
	m.Mbps = round(float64(s.bytes) * 8 / d.Seconds() / 1e6)
	m.Jitter = round(s.jitter)
	if m.Packets > 2 {
		m.PacketVariation = round(s.variation / float64(m.Packets-2))
	}
	m.Keyframes = len(s.keys)
	if m.Keyframes >= 2 {
		v := round(s.keySum / float64(m.Keyframes-1))
		m.KeyInterval = &v
	}
	if m.Keyframes >= 3 {
		v := round(s.keyDelta / float64(m.Keyframes-2))
		m.KeyJitter = &v
	}
	return m
}
