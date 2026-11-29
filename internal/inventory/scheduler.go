package inventory

import (
	"context"
	"errors"
	"net/netip"
	"netpulse/internal/probeops"
	"netpulse/internal/scanner"
	"sort"
	"strings"
	"sync"
	"time"
)

type Plan struct {
	Name    string `json:"name"`
	Minutes int    `json:"minutes"`
	Targets string `json:"targets"`
	Preset  string `json:"preset"`
	Ports   string `json:"ports"`
	Enabled bool   `json:"enabled"`
}

func (p Plan) Config() (scanner.BatchConfig, error) {
	c := scanner.BatchConfig{}
	if len(strings.TrimSpace(p.Name)) == 0 || len(p.Name) > 96 || strings.TrimSpace(p.Name) != p.Name {
		return c, errors.New("请输入 1–96 字节的计划名")
	}
	if p.Minutes != 15 && p.Minutes != 30 && p.Minutes != 60 {
		return c, errors.New("巡检周期为 15、30 或 60 分钟")
	}
	switch p.Preset {
	case "hosts", "camera", "top100":
	default:
		return c, errors.New("请选择轻量内网巡检预设")
	}
	ips, e := probeops.ParseTargets(p.Targets)
	if e != nil || len(ips) > 64 {
		return c, errors.New("轻量巡检每个计划须为 1–64 个内网地址")
	}
	for _, s := range ips {
		ip := netip.MustParseAddr(s)
		if !ip.IsPrivate() && !ip.IsLoopback() && !ip.IsLinkLocalUnicast() {
			return c, errors.New("巡检目标须为内网地址")
		}
	}
	c = scanner.BatchConfig{Targets: strings.Join(ips, ","), Preset: p.Preset, Ports: p.Ports, Speed: 1, Concurrency: 4, IntervalMS: 50, TimeoutMS: 600}
	if e = scanner.ValidateInspection(c); e != nil {
		return c, e
	}
	return c, nil
}

type scheduled struct {
	p   Plan
	due time.Time
}
type Scheduler struct {
	mu     sync.Mutex
	plans  map[string]scheduled
	active string
	stop   context.CancelFunc
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	run    func(context.Context, Plan)
}

func NewScheduler(ctx context.Context, run func(context.Context, Plan)) *Scheduler {
	c, cancel := context.WithCancel(ctx)
	s := &Scheduler{ctx: c, cancel: cancel, plans: map[string]scheduled{}, run: run}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-c.Done():
				return
			case now := <-t.C:
				s.tick(now)
			}
		}
	}()
	return s
}
func (s *Scheduler) Set(p Plan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old, ok := s.plans[p.Name]; ok && old.p == p {
		return
	}
	if s.active == p.Name && s.stop != nil {
		s.stop()
	}
	if !p.Enabled {
		delete(s.plans, p.Name)
		return
	}
	s.plans[p.Name] = scheduled{p, time.Now().Add(time.Duration(p.Minutes) * time.Minute)}
}
func (s *Scheduler) tick(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || s.active != "" {
		return
	}
	var keys []string
	for k, v := range s.plans {
		if !v.due.After(now) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return
	}
	sort.Strings(keys)
	v := s.plans[keys[0]]
	v.due = now.Add(time.Duration(v.p.Minutes) * time.Minute)
	s.plans[v.p.Name] = v
	ctx, cancel := context.WithCancel(s.ctx)
	s.active = v.p.Name
	s.stop = cancel
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		s.run(ctx, v.p)
		s.mu.Lock()
		s.active = ""
		s.stop = nil
		s.mu.Unlock()
	}()
}
func (s *Scheduler) Close() { s.mu.Lock(); s.cancel(); s.mu.Unlock(); s.wg.Wait() }
