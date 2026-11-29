package netcard

import (
	"context"
	"fmt"
	"net"
	"sort"
	"sync"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
)

type EdgeDetector struct{ links map[string]linkState }
type linkState struct {
	stable, last bool
	count        int
	initialized  bool
}

func (d *EdgeDetector) Step(id string, up bool) bool {
	if d.links == nil {
		d.links = map[string]linkState{}
	}
	s := d.links[id]
	if !s.initialized {
		d.links[id] = linkState{stable: up, last: up, count: 2, initialized: true}
		return false
	}
	if s.last != up {
		s.last = up
		s.count = 1
	} else {
		s.count = min(2, s.count+1)
	}
	triggered := s.count >= 2 && !s.stable && up
	if s.count >= 2 {
		s.stable = up
	}
	d.links[id] = s
	return triggered
}

type SentinelResult struct {
	Time     string  `json:"time"`
	Name     string  `json:"name"`
	Level    string  `json:"level"`
	Message  string  `json:"message"`
	SmallRTT float64 `json:"smallRtt"`
	LargeRTT float64 `json:"largeRtt"`
}
type SentinelView struct {
	Running bool             `json:"running"`
	Results []SentinelResult `json:"results"`
}
type Sentinel struct {
	OnLinkUp func(context.Context, int) error
	ctx      context.Context
	exec     Executor
	alert    func(context.Context, string, bool)
	mu       sync.Mutex
	done     chan struct{}
	cancel   context.CancelFunc
	closed   bool
	view     SentinelView
}

func NewSentinel(ctx context.Context, e Executor, alert func(context.Context, string, bool)) *Sentinel {
	return &Sentinel{ctx: ctx, exec: e, alert: alert}
}
func (s *Sentinel) View() SentinelView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.view
	v.Results = append([]SentinelResult{}, v.Results...)
	return v
}
func (s *Sentinel) Set(enabled bool) error {
	s.mu.Lock()
	if enabled {
		defer s.mu.Unlock()
		if s.closed {
			return context.Canceled
		}
		if s.view.Running {
			return nil
		}
		ctx, cancel := context.WithCancel(s.ctx)
		s.cancel = cancel
		s.done = make(chan struct{})
		s.view.Running = true
		go s.run(ctx, s.done)
		return nil
	}
	done := s.done
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if done != nil {
		<-done
	}
	return nil
}
func (s *Sentinel) Close() { s.mu.Lock(); s.closed = true; s.mu.Unlock(); _ = s.Set(false) }
func (s *Sentinel) record(r SentinelResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.view.Results = append(s.view.Results, r)
	if len(s.view.Results) > 40 {
		s.view.Results = s.view.Results[len(s.view.Results)-40:]
	}
}

func (s *Sentinel) run(ctx context.Context, done chan struct{}) {
	defer func() { s.mu.Lock(); s.view.Running = false; close(done); s.mu.Unlock() }()
	detector := EdgeDetector{}
	wired := []Adapter{}
	var jobs sync.WaitGroup
	defer jobs.Wait()
	busy := make(chan struct{}, 4)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	updateAt := time.Time{}
	for {
		if ctx.Err() != nil {
			return
		}
		if time.Now().After(updateAt) {
			inv, err := s.exec.Inspect(ctx)
			if err != nil {
				s.record(SentinelResult{Time: time.Now().Format(time.RFC3339), Level: "amber", Message: "网卡清单暂不可用：" + err.Error()})
			} else {
				wired = nil
				for _, a := range inv.Adapters {
					if a.Wired {
						wired = append(wired, a)
					}
				}
			}
			updateAt = time.Now().Add(time.Minute)
		}
		links, _ := net.Interfaces()
		by := map[int]bool{}
		for _, v := range links {
			by[v.Index] = v.Flags&net.FlagUp != 0
		}
		for _, a := range wired {
			if detector.Step(a.ID, by[a.Index]) {
				select {
				case busy <- struct{}{}:
					jobs.Add(1)
					go func(a Adapter) {
						defer jobs.Done()
						defer func() { <-busy }()
						job, cancel := context.WithTimeout(ctx, 8*time.Second)
						defer cancel()
						r := s.diagnose(job, a)
						if ctx.Err() == nil {
							s.record(r)
							if s.alert != nil {
								s.alert(job, r.Name+"："+r.Message, false)
							}
							if s.OnLinkUp != nil {
								if e := s.OnLinkUp(ctx, a.Index); e != nil && ctx.Err() == nil {
									s.record(SentinelResult{Time: time.Now().Format(time.RFC3339), Name: a.Name, Level: "amber", Message: "二层发现：" + e.Error()})
								}
							}
						}
					}(a)
				default:
					s.record(SentinelResult{Time: time.Now().Format(time.RFC3339), Name: a.Name, Level: "amber", Message: "同时有多个网口变化，请打开网卡管家检查"})
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Sentinel) diagnose(ctx context.Context, a Adapter) SentinelResult {
	result := SentinelResult{Time: time.Now().Format(time.RFC3339), Name: a.Name, Level: "amber"}
	// Reserve half the budget for actual link-local gateway probes.
	for attempt := 0; attempt < 2; attempt++ {
		inspect, cancel := context.WithTimeout(ctx, 2200*time.Millisecond)
		fresh, err := s.exec.Inspect(inspect)
		cancel()
		if err == nil {
			for _, v := range fresh.Adapters {
				if v.ID == a.ID {
					a = v
					break
				}
			}
		}
		if len(a.Gateways) > 0 || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(400 * time.Millisecond):
		}
	}
	speed := fmt.Sprintf("%.0f Mbps", a.SpeedMbps)
	if a.SpeedMbps <= 0 {
		speed = "速率未知"
	}
	switch a.Duplex {
	case "Full":
		speed += " · 全双工"
	case "Half":
		speed += " · 半双工"
	default:
		speed += " · 双工未知"
	}
	result.Message = speed + "，网关暂不可用"
	if a.Status != "Up" {
		result.Message += "；未确认物理连接"
		return result
	}
	sort.Slice(a.Gateways, func(i, j int) bool { return a.Gateways[i].Metric < a.Gateways[j].Metric })
	if len(a.Gateways) == 0 {
		return result
	}
	gateway := a.Gateways[0].NextHop
	var source string
	if ni, e := net.InterfaceByIndex(a.Index); e == nil {
		addrs, _ := ni.Addrs()
		for _, addr := range addrs {
			ip, sub, e := net.ParseCIDR(addr.String())
			if e == nil && ip.To4() != nil && sub.Contains(net.ParseIP(gateway)) {
				source = ip.String()
				break
			}
		}
	}
	if source == "" {
		result.Message = speed + "，本接口尚未获得能访问网关的 IPv4"
		return result
	}
	startARP, _ := envcheck.ARP(ctx)
	sizes := []int{64, 1400}
	var values [2][3]float64
	var wait sync.WaitGroup
	for i, size := range sizes {
		wait.Add(1)
		go func(i, size int) {
			defer wait.Done()
			for j := 0; j < 3; j++ {
				p := ping.Probe(ctx, ping.Config{Target: gateway, Address: gateway, Source: source, Protocol: "icmp", Size: size, DF: true, TimeoutMS: 450}, j+1)
				values[i][j] = p.RTTMs
				if p.Status != "success" {
					values[i][j] = -1
				}
			}
		}(i, size)
	}
	wait.Wait()
	endARP, _ := envcheck.ARP(ctx)
	small, large := sampleMetrics(values[0][:]), sampleMetrics(values[1][:])
	result.SmallRTT, result.LargeRTT = small.avg, large.avg
	result.Message = fmt.Sprintf("%s，网关 64B/1400B 响应 %d/3 与 %d/3，抖动 %.2f/%.2fms", speed, small.n, large.n, small.jitter, large.jitter)
	switch {
	case startARP[gateway] != "" && endARP[gateway] != "" && startARP[gateway] != endARP[gateway]:
		result.Level = "red"
		result.Message += "；网关 MAC 跳变，疑似地址冲突"
	case small.n == 0 || large.n < small.n:
		result.Level = "red"
		result.Message += "；检查网关可达性、MTU 和链路"
	case a.Duplex == "Half" || (a.SpeedMbps > 0 && a.SpeedMbps <= 100) || large.jitter-small.jitter > 10:
		result.Message += "；建议检查线缆、水晶头或光口协商"
	case a.SpeedMbps > 100 && a.Duplex == "Full" && large.n == 3 && small.n == 3:
		result.Level = "green"
		result.Message += "；本次链路体检通过"
	}
	return result
}

type linkStats struct {
	n           int
	avg, jitter float64
}

func sampleMetrics(values []float64) linkStats {
	var m linkStats
	last := 0.
	for _, x := range values {
		if x < 0 {
			continue
		}
		if m.n > 0 {
			m.jitter += max(x-last, last-x)
		}
		m.n++
		m.avg += x
		last = x
	}
	if m.n > 0 {
		m.avg /= float64(m.n)
	}
	if m.n > 1 {
		m.jitter /= float64(m.n - 1)
	}
	return m
}
