// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"math"
	"net"
	"sort"
	"sync"
	"time"
)

type Timing struct {
	P95      float64 `json:"p95"`
	recent   [120]float64
	Replies  int     `json:"replies"`
	Attempts int     `json:"attempts"`
	Average  float64 `json:"average"`
	Peak     float64 `json:"peak"`
	Jitter   float64 `json:"jitter"`
	Loss     float64 `json:"loss"`
	total    float64
	last     float64
}

func (r *Timing) add(rtt float64, ok bool) {
	r.Attempts++
	if ok {
		if r.Replies != 0 {
			r.Jitter += (math.Abs(rtt-r.last) - r.Jitter) / 16
		}
		r.last = rtt
		r.recent[r.Replies%len(r.recent)] = rtt
		r.Replies++
		sorted := r.recent
		size := min(len(sorted), r.Replies)
		sort.Float64s(sorted[:size])
		r.P95 = sorted[int(math.Ceil(.95*float64(size)))-1]
		r.total += rtt
		r.Average = r.total / float64(r.Replies)
		r.Peak = max(r.Peak, rtt)
	}
	r.Loss = 100 * float64(r.Attempts-r.Replies) / float64(r.Attempts)
}

type EchoTiming struct {
	Idle      Timing `json:"idle"`
	Load      Timing `json:"load"`
	Congested bool   `json:"congested"`
}

func compareTiming(idle, load Timing) EchoTiming {
	return EchoTiming{Idle: idle, Load: load, Congested: load.Loss > 0 || (idle.Replies > 0 && load.Replies > 0 && load.Average-idle.Average > 50)}
}

type echoLink struct {
	target, key string
	source      net.IP
	conn        wire
}

func (e *echoLink) close() {
	if e.conn.TCPConn != nil {
		_ = e.conn.Close()
		e.conn = wire{}
	}
}

func (e *echoLink) sample(parent context.Context) (float64, bool) {
	ctx, cancel := context.WithTimeout(parent, 400*time.Millisecond)
	defer cancel()
	if e.conn.TCPConn == nil {
		w, err := dial(ctx, e.target, e.source)
		if err != nil {
			return 0, false
		}
		e.conn = w
		_ = w.SetDeadline(time.Now().Add(400 * time.Millisecond))
		if err = w.send(frame{Protocol: protocol, Kind: "echo", Key: e.key}); err != nil {
			e.close()
			return 0, false
		}
	}
	w := e.conn
	stop := context.AfterFunc(ctx, func() { _ = w.Close() })
	defer stop()
	_ = w.SetDeadline(time.Now().Add(400 * time.Millisecond))
	start := time.Now()
	if w.send(frame{Kind: "ping"}) == nil {
		if _, err := w.require("pong"); err == nil {
			return float64(time.Since(start)) / float64(time.Millisecond), true
		}
	}
	e.close()
	return 0, false
}

type liveTiming struct {
	mu   sync.Mutex
	load Timing
}

func (l *liveTiming) read() Timing             { l.mu.Lock(); defer l.mu.Unlock(); return l.load }
func (l *liveTiming) add(rtt float64, ok bool) { l.mu.Lock(); defer l.mu.Unlock(); l.load.add(rtt, ok) }
