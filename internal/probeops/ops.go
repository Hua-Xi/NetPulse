// Package probeops orchestrates bounded MTU, size and address sweeps over the
// same probe engine used by the desktop and CLI. It never changes network state.
package probeops

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"netpulse/internal/diag"
	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
)

const MaxTargets = 4096

type MTUConfig struct {
	Target    string `json:"target"`
	MinMTU    int    `json:"minMTU"`
	MaxMTU    int    `json:"maxMTU"`
	TimeoutMS int    `json:"timeoutMs"`
	Source    string `json:"source"`
}
type MTUTrial struct {
	MTU    int     `json:"mtu"`
	Status string  `json:"status"`
	RTTMs  float64 `json:"rttMs"`
}
type MTUResult struct {
	MTU            int        `json:"mtu"`
	PayloadSize    int        `json:"payloadSize"`
	Verified       bool       `json:"verified"`
	CeilingReached bool       `json:"ceilingReached"`
	Reason         string     `json:"reason"`
	Trials         []MTUTrial `json:"trials"`
}

func (c MTUConfig) Normalize() MTUConfig {
	if c.MinMTU == 0 {
		c.MinMTU = 576
	}
	if c.MaxMTU == 0 {
		c.MaxMTU = 1500
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1000
	}
	return c
}
func ValidateMTU(c MTUConfig) error {
	c = c.Normalize()
	if c.MinMTU < 576 || c.MaxMTU > 9000 || c.MinMTU > c.MaxMTU {
		return errors.New("MTU 范围必须为 576–9000，且起始值不大于终止值")
	}
	return ping.Validate(ping.Config{Target: c.Target, Source: c.Source, Protocol: "icmp", Size: c.MinMTU - 28, TimeoutMS: c.TimeoutMS, DF: true})
}

type probeFn func(context.Context, ping.Config, int) ping.Sample

func RunMTU(ctx context.Context, c MTUConfig, notify func(MTUResult)) (MTUResult, error) {
	c = c.Normalize()
	if err := ValidateMTU(c); err != nil {
		return MTUResult{}, err
	}
	p, err := ping.Resolve(ctx, ping.Config{Target: c.Target, Source: c.Source, Protocol: "icmp", Size: c.MinMTU - 28, TimeoutMS: c.TimeoutMS, DF: true})
	if err != nil {
		return MTUResult{}, err
	}
	if ip, _, _ := strings.Cut(p.Address, "%"); net.ParseIP(ip).To4() == nil {
		return MTUResult{}, errors.New("本版自动 Path MTU 使用 IPv4 DF 探测，请填写 IPv4 目标")
	}
	return mtuSearch(ctx, c, p, ping.Probe, notify)
}
func mtuSearch(ctx context.Context, c MTUConfig, p ping.Config, probe probeFn, notify func(MTUResult)) (MTUResult, error) {
	r := MTUResult{Trials: []MTUTrial{}}
	try := func(mtu int) (bool, error) {
		p.Size = mtu - 28
		for retry := 0; retry < 2; retry++ {
			if err := ctx.Err(); err != nil {
				return false, err
			}
			s := probe(ctx, p, len(r.Trials)+1)
			r.Trials = append(r.Trials, MTUTrial{mtu, s.Status, s.RTTMs})
			if notify != nil {
				cp := r
				cp.Trials = append([]MTUTrial(nil), r.Trials...)
				notify(cp)
			}
			switch s.Status {
			case "success":
				return true, nil
			case "packet_too_big":
				return false, nil
			case "cancelled":
				return false, context.Canceled
			case "timeout":
				continue
			default:
				return false, fmt.Errorf("MTU 探测中断：%s %s", s.Status, s.Error)
			}
		}
		return false, errors.New("连续未收到响应，无法区分禁 Ping 与 MTU 黑洞，不能据此推算 MTU")
	}
	ok, err := try(c.MinMTU)
	if err != nil {
		r.Reason = err.Error()
		return r, err
	}
	if !ok {
		r.Reason = "下界也收到需分片响应，请减小下界或检查隧道链路"
		return r, errors.New(r.Reason)
	}
	best := c.MinMTU
	lo, hi := c.MinMTU+1, c.MaxMTU
	for lo <= hi {
		mid := lo + (hi-lo)/2
		ok, err = try(mid)
		if err != nil {
			r.Reason = err.Error()
			return r, err
		}
		if ok {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	r.MTU = best
	r.PayloadSize = best - 28
	r.Verified = true
	r.CeilingReached = best == c.MaxMTU
	if r.CeilingReached {
		r.Reason = "已验证达到所设上限；真实 Path MTU 可能更大"
	} else {
		r.Reason = "以 IPv4 20 字节头 + ICMP 8 字节头计算；当前路径下最大已验证不分片 MTU"
	}
	if notify != nil {
		notify(r)
	}
	return r, nil
}

type SizeConfig struct {
	Target     string `json:"target"`
	StartSize  int    `json:"startSize"`
	EndSize    int    `json:"endSize"`
	Step       int    `json:"step"`
	Count      int    `json:"count"`
	TimeoutMS  int    `json:"timeoutMs"`
	IntervalMS int    `json:"intervalMs"`
	Source     string `json:"source"`
}
type SizeResult struct {
	Size  int        `json:"size"`
	Stats ping.Stats `json:"stats"`
}

func (c SizeConfig) Normalize() SizeConfig {
	if c.StartSize == 0 {
		c.StartSize = 32
	}
	if c.EndSize == 0 {
		c.EndSize = 1472
	}
	if c.Step == 0 {
		c.Step = 128
	}
	if c.Count == 0 {
		c.Count = 3
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1000
	}
	if c.IntervalMS == 0 {
		c.IntervalMS = 100
	}
	return c
}
func ValidateSize(c SizeConfig) error {
	c = c.Normalize()
	if c.StartSize < 1 || c.EndSize > 8972 || c.StartSize > c.EndSize || c.Step < 1 || c.Step > 8972 {
		return errors.New("载荷大小须为 1–8972 字节，起点不大于终点，步长大于 0")
	}
	points := (c.EndSize-c.StartSize)/c.Step + 1
	if points > 256 || c.Count < 1 || c.Count > 100 || points*c.Count > 4096 {
		return errors.New("单次最多 256 个大小、每个 1–100 包、总计不超过 4096 包")
	}
	return ping.Validate(ping.Config{Target: c.Target, Source: c.Source, Size: c.StartSize, Count: c.Count, TimeoutMS: c.TimeoutMS, IntervalMS: c.IntervalMS, DF: true})
}
func RunSize(ctx context.Context, c SizeConfig, notify func(SizeResult)) error {
	c = c.Normalize()
	if err := ValidateSize(c); err != nil {
		return err
	}
	for size := c.StartSize; size <= c.EndSize; size += c.Step {
		if err := ctx.Err(); err != nil {
			return err
		}
		result := SizeResult{Size: size}
		err := ping.Run(ctx, ping.Config{Target: c.Target, Source: c.Source, Protocol: "icmp", Size: size, Count: c.Count, TimeoutMS: c.TimeoutMS, IntervalMS: c.IntervalMS, DF: true}, func(_ ping.Sample, s ping.Stats) { result.Stats = s })
		if err != nil {
			return err
		}
		if notify != nil {
			notify(result)
		}
	}
	return nil
}

type SweepConfig struct {
	Targets     string `json:"targets"`
	Concurrency int    `json:"concurrency"`
	TimeoutMS   int    `json:"timeoutMs"`
	Source      string `json:"source"`
}
type SweepResult struct {
	Address string  `json:"address"`
	Online  bool    `json:"online"`
	Status  string  `json:"status"`
	RTTMs   float64 `json:"rttMs"`
	MAC     string  `json:"mac"`
	Vendor  string  `json:"vendor"`
	Error   string  `json:"error"`
}

func (c SweepConfig) Normalize() SweepConfig {
	if c.Concurrency == 0 {
		c.Concurrency = 32
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1000
	}
	return c
}
func ValidateSweep(c SweepConfig) error {
	c = c.Normalize()
	if c.Concurrency < 1 || c.Concurrency > 64 {
		return errors.New("扫描并发必须为 1–64")
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 5000 {
		return errors.New("超时必须为 100–5000 毫秒")
	}
	targets, err := ParseTargets(c.Targets)
	if err != nil {
		return err
	}
	return ping.Validate(ping.Config{Target: targets[0], Source: c.Source, TimeoutMS: c.TimeoutMS})
}

// ParseTargets expands only literal IP addresses, CIDR or IPv4 ranges. It
// checks prefix cardinality before allocation, protecting against /8 input.
func ParseTargets(input string) ([]string, error) {
	if len(input) > 1<<20 {
		return nil, errors.New("目标文本过长")
	}
	seen := map[netip.Addr]bool{}
	out := []string{}
	add := func(a netip.Addr) error {
		a = a.Unmap()
		if !a.IsValid() || a.IsUnspecified() || a.IsMulticast() {
			return errors.New("不支持未指定地址或组播地址")
		}
		if !seen[a] {
			if len(out) >= MaxTargets {
				return fmt.Errorf("单次最多 %d 个地址", MaxTargets)
			}
			seen[a] = true
			out = append(out, a.String())
		}
		return nil
	}
	for _, line := range strings.FieldsFunc(input, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ';' || r == ' ' || r == '\t' }) {
		if strings.Contains(line, "/") {
			prefix, err := netip.ParsePrefix(line)
			if err != nil {
				return nil, fmt.Errorf("无效 CIDR：%s", line)
			}
			bits := prefix.Addr().BitLen() - prefix.Bits()
			if bits > 12 {
				return nil, fmt.Errorf("网段 %s 太大：单次最多 %d 个地址", line, MaxTargets)
			}
			prefix = prefix.Masked()
			n := 1 << bits
			addr := prefix.Addr()
			for i := 0; i < n; i++ {
				if !(addr.Is4() && bits >= 2 && (i == 0 || i == n-1)) {
					if err := add(addr); err != nil {
						return nil, err
					}
				}
				addr = addr.Next()
			}
			continue
		}
		if strings.Contains(line, "-") {
			left, right, _ := strings.Cut(line, "-")
			a, err := netip.ParseAddr(left)
			if err != nil || !a.Is4() {
				return nil, fmt.Errorf("无效 IPv4 范围：%s", line)
			}
			if !strings.Contains(right, ".") {
				v, e := strconv.Atoi(right)
				if e != nil || v < 0 || v > 255 {
					return nil, fmt.Errorf("无效范围终点：%s", right)
				}
				b := a.As4()
				b[3] = byte(v)
				right = netip.AddrFrom4(b).String()
			}
			b, err := netip.ParseAddr(right)
			if err != nil || !b.Is4() || a.Compare(b) > 0 {
				return nil, fmt.Errorf("无效 IPv4 范围：%s", line)
			}
			count := 0
			for current := a; current.Compare(b) <= 0; current = current.Next() {
				count++
				if count > MaxTargets {
					return nil, errors.New("地址范围过大")
				}
				if err := add(current); err != nil {
					return nil, err
				}
				if current == b {
					break
				}
			}
			continue
		}
		a, err := netip.ParseAddr(line)
		if err != nil {
			return nil, fmt.Errorf("无效 IP：%s", line)
		}
		if err := add(a); err != nil {
			return nil, err
		}
	}
	if len(out) == 0 {
		return nil, errors.New("请填写 CIDR、IP 范围或多行 IP")
	}
	return out, nil
}
func RunSweep(ctx context.Context, c SweepConfig, notify func(SweepResult)) error {
	c = c.Normalize()
	if err := ValidateSweep(c); err != nil {
		return err
	}
	targets, _ := ParseTargets(c.Targets)
	arp, _ := envcheck.ARP(ctx)
	missing := []SweepResult{}
	err := sweepWith(ctx, c, targets, ping.Probe, arp, func(r SweepResult) {
		if r.MAC == "" {
			missing = append(missing, r)
		}
		if notify != nil {
			notify(r)
		}
	})
	// Native ICMP may populate new neighbor entries. Refresh once after all
	// probes, rather than showing only the cache that existed before the scan.
	if err == nil && len(missing) > 0 {
		fresh, e := envcheck.ARP(ctx)
		if e == nil {
			for _, r := range missing {
				if mac := fresh[r.Address]; mac != "" {
					r.MAC = mac
					r.Vendor = diag.LookupVendor(mac)
					if notify != nil {
						notify(r)
					}
				}
			}
		}
	}
	return err
}
func sweepWith(ctx context.Context, c SweepConfig, targets []string, probe probeFn, arp map[string]string, notify func(SweepResult)) error {
	jobs := make(chan string)
	results := make(chan SweepResult, c.Concurrency)
	var wg sync.WaitGroup
	for i := 0; i < c.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				if ctx.Err() != nil {
					return
				}
				p := ping.Config{Target: target, Address: target, Protocol: "icmp", TimeoutMS: c.TimeoutMS, Size: 32, Source: c.Source}
				s := probe(ctx, p, 1)
				if s.Status == "cancelled" {
					return
				}
				mac := arp[target]
				r := SweepResult{target, s.Status == "success", s.Status, s.RTTMs, mac, diag.LookupVendor(mac), s.Error}
				select {
				case results <- r:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, a := range targets {
			select {
			case jobs <- a:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { wg.Wait(); close(results) }()
	for r := range results {
		if notify != nil {
			notify(r)
		}
	}
	return ctx.Err()
}
func SortSweep(results []SweepResult) {
	sort.Slice(results, func(i, j int) bool {
		a, _ := netip.ParseAddr(results[i].Address)
		b, _ := netip.ParseAddr(results[j].Address)
		return a.Compare(b) < 0
	})
}

// Wait is shared by tests and orchestrators that need a cancellable quiet gap.
func Wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
