// Package mtr repeatedly samples TTL-limited ICMP paths. Intermediate ICMP loss
// may reflect router rate limits and must never be treated as forwarding loss.
package mtr

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"netpulse/internal/ping"
	"netpulse/internal/probeclock"
)

type Config struct {
	Target     string `json:"target"`
	Count      int    `json:"count"`
	IntervalMS int    `json:"intervalMs"`
	TimeoutMS  int    `json:"timeoutMs"`
	MaxHops    int    `json:"maxHops"`
	Size       int    `json:"size"`
	Source     string `json:"source"`
}

type Hop struct {
	TTL         int     `json:"ttl"`
	Address     string  `json:"address"`
	Sent        int     `json:"sent"`
	Received    int     `json:"received"`
	LossPct     float64 `json:"lossPercent"`
	LastMs      float64 `json:"lastMs"`
	AvgMs       float64 `json:"avgMs"`
	BestMs      float64 `json:"bestMs"`
	WorstMs     float64 `json:"worstMs"`
	JitterMs    float64 `json:"jitterMs"`
	P95Ms       float64 `json:"p95Ms"`
	Status      string  `json:"status"`
	Reached     bool    `json:"reached"`
	jitterSum   float64
	lastSuccess float64
	recent      []float64
}

type Snapshot struct {
	Round        int           `json:"round"`
	Time         string        `json:"time"`
	Target       string        `json:"target"`
	Hops         []Hop         `json:"hops"`
	Complete     bool          `json:"complete"`
	RouteChanges []RouteChange `json:"routeChanges"`
	LoopDetected bool          `json:"loopDetected"`
}

type RouteChange struct {
	Round int    `json:"round"`
	TTL   int    `json:"ttl"`
	From  string `json:"from"`
	To    string `json:"to"`
	Time  string `json:"time"`
}

func (c Config) Normalize() Config {
	if c.IntervalMS == 0 {
		c.IntervalMS = 1000
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1000
	}
	if c.MaxHops == 0 {
		c.MaxHops = 30
	}
	if c.Size == 0 {
		c.Size = 32
	}
	return c
}

func Validate(c Config) error {
	c = c.Normalize()
	if c.MaxHops < 1 || c.MaxHops > 64 {
		return errors.New("最大跳数必须在 1–64 之间")
	}
	return ping.Validate(ping.Config{Target: c.Target, Protocol: "icmp", Count: c.Count, IntervalMS: c.IntervalMS, TimeoutMS: c.TimeoutMS, Size: c.Size, Source: c.Source})
}

func (h *Hop) update(s ping.Sample) {
	h.Sent++
	h.Status = s.Status
	h.Reached = s.Status == "success"
	if s.Responded && (s.Status == "success" || s.Status == "ttl_expired" || s.Status == "unreachable" || s.Status == "packet_too_big") {
		h.Address = s.Address
		h.Received++
		h.LastMs = s.RTTMs
		if h.Received == 1 {
			h.BestMs = s.RTTMs
			h.WorstMs = s.RTTMs
		} else {
			h.BestMs = math.Min(h.BestMs, s.RTTMs)
			h.WorstMs = math.Max(h.WorstMs, s.RTTMs)
			h.jitterSum += math.Abs(s.RTTMs - h.lastSuccess)
			h.JitterMs = h.jitterSum / float64(h.Received-1)
		}
		h.AvgMs += (s.RTTMs - h.AvgMs) / float64(h.Received)
		h.lastSuccess = s.RTTMs
		if len(h.recent) == 4096 {
			copy(h.recent, h.recent[1:])
			h.recent = h.recent[:4095]
		}
		h.recent = append(h.recent, s.RTTMs)
		ordered := append([]float64(nil), h.recent...)
		sort.Float64s(ordered)
		h.P95Ms = ordered[int(math.Ceil(float64(len(ordered))*.95))-1]
	} else {
		h.LastMs = 0
	}
	h.LossPct = float64(h.Sent-h.Received) * 100 / float64(h.Sent)
}

// Run probes the complete path again each round, allowing a changing path to be
// discovered. Count is rounds (0 continuous); interval is minimum round spacing.
// It emits after every hop, so a silent route does not freeze the interface.
func Run(ctx context.Context, c Config, onSnapshot func(Snapshot)) error {
	c = c.Normalize()
	if err := Validate(c); err != nil {
		return err
	}
	p, err := ping.Resolve(ctx, ping.Config{Target: c.Target, Protocol: "icmp", IntervalMS: c.IntervalMS, TimeoutMS: c.TimeoutMS, Size: c.Size, Source: c.Source})
	if err != nil {
		return err
	}
	hops := make([]Hop, c.MaxHops)
	for i := range hops {
		hops[i].TTL = i + 1
		hops[i].Address = "*"
	}
	changes := make([]RouteChange, 0)
	for round := 1; c.Count == 0 || round <= c.Count; round++ {
		start := probeclock.Now()
		seen := make(map[string]bool)
		loopDetected := false
		for ttl := 1; ttl <= c.MaxHops; ttl++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			p.TTL = ttl
			s := ping.Probe(ctx, p, round)
			if s.Status == "cancelled" {
				return ctx.Err()
			}
			previous := hops[ttl-1].Address
			hops[ttl-1].update(s)
			if hops[ttl-1].Received > 0 && previous != "*" && s.Address != "" && s.Address != previous && (s.Status == "success" || s.Status == "ttl_expired") {
				changes = append(changes, RouteChange{Round: round, TTL: ttl, From: previous, To: s.Address, Time: time.Now().Format(time.RFC3339Nano)})
				if len(changes) > 256 {
					changes = changes[len(changes)-256:]
				}
			}
			if s.Status == "success" || s.Status == "ttl_expired" {
				if seen[s.Address] {
					loopDetected = true
				}
				seen[s.Address] = true
			}
			end := s.Status == "success" || ttl == c.MaxHops
			visible := ttl
			// During an in-progress round retain rows from prior rounds, then trim
			// to the newly discovered destination when the current path completes.
			if !end {
				for i := ttl; i < len(hops); i++ {
					if hops[i].Sent > 0 {
						visible = i + 1
					}
				}
			}
			copyHops := append([]Hop(nil), hops[:visible]...)
			if onSnapshot != nil {
				onSnapshot(Snapshot{Round: round, Time: time.Now().Format(time.RFC3339Nano), Target: c.Target, Hops: copyHops, Complete: end, RouteChanges: append([]RouteChange(nil), changes...), LoopDetected: loopDetected})
			}
			if s.Status == "error" {
				return errors.New(s.Error)
			}
			if end {
				for i := ttl; i < len(hops); i++ {
					hops[i] = Hop{TTL: i + 1, Address: "*"}
				}
				break
			}
		}
		if c.Count > 0 && round == c.Count {
			break
		}
		delay := time.Duration(c.IntervalMS)*time.Millisecond - probeclock.Since(start)
		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil
}
