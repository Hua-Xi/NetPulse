// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"time"
)

type Echo func(context.Context, string, string) (time.Duration, error)

type guardTarget struct {
	ip       string
	baseline time.Duration
	lost     int
}

type guardFailure struct{ ip, problem string }

func (e guardFailure) Error() string {
	return fmt.Sprintf("已触发业务保护熔断：盯防目标（%s）%s，已停止测速。", e.ip, e.problem)
}

func (g *guardTarget) check(rtt time.Duration, err error) error {
	if err != nil {
		g.lost++
		if g.lost >= 2 {
			return guardFailure{g.ip, "连续两次未回应"}
		}
		return nil
	}
	g.lost = 0
	if rtt > 80*time.Millisecond && rtt > 3*g.baseline {
		return guardFailure{g.ip, fmt.Sprintf("延迟升至 %d ms（基线 %d ms）", rtt.Milliseconds(), g.baseline.Milliseconds())}
	}
	return nil
}

func validateGuards(c Config, echo Echo) error {
	if len(c.Guards) == 0 {
		return nil
	}
	source, err := netip.ParseAddr(c.Source)
	if len(c.Guards) > 2 || echo == nil || err != nil || !localAddress(source) {
		return errors.New("业务盯防需要指定本机网卡，可填 1–2 个局域网 IPv4")
	}
	seen := map[string]bool{}
	for _, ip := range c.Guards {
		addr, err := netip.ParseAddr(ip)
		if err != nil || !localAddress(addr) || addr == source || seen[ip] {
			return errors.New("请填写不同于本机的局域网盯防 IPv4，地址不能重复")
		}
		seen[ip] = true
	}
	return nil
}

type guardSample struct {
	i   int
	rtt time.Duration
	err error
}

func sampleGuards(ctx context.Context, c Config, echo Echo) []guardSample {
	done := make(chan guardSample, len(c.Guards))
	for i, ip := range c.Guards {
		go func() {
			probe, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
			defer cancel()
			rtt, err := echo(probe, c.Source, ip)
			done <- guardSample{i, rtt, err}
		}()
	}
	samples := make([]guardSample, 0, len(c.Guards))
	for range c.Guards {
		samples = append(samples, <-done)
	}
	return samples
}

func guardBaseline(ctx context.Context, c Config, echo Echo) ([]guardTarget, error) {
	start := time.Now()
	values := make([][]time.Duration, len(c.Guards))
	for i := range 4 {
		if err := wait(ctx, start.Add(time.Duration(i)*samplePeriod)); err != nil {
			return nil, err
		}
		for _, s := range sampleGuards(ctx, c, echo) {
			if s.err == nil {
				values[s.i] = append(values[s.i], s.rtt)
			}
		}
	}
	if err := wait(ctx, start.Add(2*time.Second)); err != nil {
		return nil, err
	}
	targets := make([]guardTarget, len(c.Guards))
	for i, ip := range c.Guards {
		a := values[i]
		if len(a) < 2 {
			return nil, fmt.Errorf("盯防目标 %s 基线回应不足，测速未开始", ip)
		}
		sort.Slice(a, func(i, j int) bool { return a[i] < a[j] })
		targets[i] = guardTarget{ip: ip, baseline: a[len(a)/2]}
	}
	return targets, nil
}

func watchGuards(ctx context.Context, c Config, echo Echo, targets []guardTarget, cancel context.CancelCauseFunc) {
	tick := time.NewTicker(samplePeriod)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			for _, s := range sampleGuards(ctx, c, echo) {
				if ctx.Err() != nil {
					return
				}
				if err := targets[s.i].check(s.rtt, s.err); err != nil {
					cancel(err)
					return
				}
			}
		}
	}
}
