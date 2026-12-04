// Package ghostloss records simultaneous Android network observations on up to four network segments.
package ghostloss

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/networkinput"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Targets     []string `json:"targets"`
	IntervalMS  int      `json:"intervalMs"`
	DurationSec int      `json:"durationSec"`
	ThresholdMS int      `json:"thresholdMs"`
	Route       []string `json:"route"`
}
type Point struct {
	OK      bool    `json:"ok"`
	RTT     float64 `json:"rtt"`
	Unknown bool    `json:"unknown,omitempty"`
	Method  string  `json:"method,omitempty"`
}
type Frame struct {
	At        int64   `json:"at"`
	ElapsedMS int64   `json:"elapsedMs"`
	Points    []Point `json:"points"`
	Event     string  `json:"event"`
}
type Report struct {
	Config Config  `json:"config"`
	Frames []Frame `json:"frames"`
}

func Normalize(c Config) (Config, error) {
	if c.IntervalMS == 0 {
		c.IntervalMS = 2000
	}
	if c.DurationSec == 0 {
		c.DurationSec = 60
	}
	if c.ThresholdMS == 0 {
		c.ThresholdMS = 100
	}
	if c.IntervalMS < 500 || c.IntervalMS > 60000 || c.DurationSec < 1 || c.DurationSec > 1800 || c.ThresholdMS < 1 || c.ThresholdMS > 60000 {
		return c, errors.New("间隔须为 500–60000 毫秒，时长 1–1800 秒，告警阈值 1–60000 毫秒")
	}
	if len(c.Targets) < 1 || len(c.Targets) > 4 {
		return c, errors.New("请填写一至四个靶点")
	}
	c.Targets = append([]string(nil), c.Targets...)
	seen := map[string]bool{}
	for i, s := range c.Targets {
		s = strings.TrimSpace(networkinput.Normalize(s))
		c.Targets[i] = s
		if s == "" {
			continue
		}
		if ip, e := netip.ParseAddr(s); e == nil {
			if ip.IsUnspecified() || ip.IsMulticast() || ip.Unmap() == netip.AddrFrom4([4]byte{255, 255, 255, 255}) || ip.Zone() != "" {
				return c, errors.New("请选择单播目标")
			}
			s = ip.Unmap().String()
		} else {
			s = strings.ToLower(strings.TrimSuffix(s, "."))
			if len(s) > 253 || strings.Trim(s, "0123456789.") == "" {
				return c, errors.New("目标 IP 或主机名无效")
			}
			for _, v := range strings.Split(s, ".") {
				if len(v) < 1 || len(v) > 63 || v[0] == '-' || v[len(v)-1] == '-' || strings.Trim(v, "abcdefghijklmnopqrstuvwxyz0123456789-") != "" {
					return c, errors.New("请填写 IP 或主机名")
				}
			}
		}
		if seen[s] {
			return c, errors.New("每个位置请填不同的目标")
		}
		seen[s] = true
		c.Targets[i] = s
	}
	if len(seen) == 0 {
		return c, errors.New("至少填写一个靶点")
	}
	if len(c.Route) > 64 {
		return c, errors.New("路由摘要最多 64 项")
	}
	route := []string{}
	for _, s := range c.Route {
		if ip, e := netip.ParseAddr(s); e == nil && ip.Zone() == "" {
			route = append(route, ip.String())
		}
	}
	c.Route = route
	return c, nil
}
func classify(c Config, p []Point) string {
	var bad, good [4]bool
	n := 0
	for i, v := range p {
		if c.Targets[i] == "" || v.Unknown {
			continue
		}
		bad[i] = !v.OK || v.RTT >= float64(c.ThresholdMS)
		good[i] = !bad[i]
		if bad[i] {
			n++
		}
	}
	switch {
	case n == 0:
		return ""
	case n == 4:
		return "四点同时异常，先检查本机、Wi-Fi 和接入网线。"
	case good[0] && bad[1] && bad[2] && bad[3]:
		return "网关稳定，从核心开始一起变差，先查汇聚上联和光纤。"
	case good[0] && good[1] && bad[2] && bad[3]:
		return "内网两点稳定，运营商跳点与业务目标同时异常，复查出口链路。"
	case bad[2] && good[3]:
		return "运营商跳点响应异常，业务目标仍正常，中间设备可能限制探测响应。"
	case good[0] && good[1] && good[2] && bad[3]:
		return "仅业务目标响应异常，复查末段链路和目标负载。"
	default:
		return "本次有靶点超时或延迟升高，对照其他靶点与后续采样再定位。"
	}
}

type probeFunc func(context.Context, string, int, int) Point

func Run(ctx context.Context, c Config, onFrame func(Frame), netw *network.Network) (Report, error) {
	return record(ctx, c, onFrame, func(ctx context.Context, target string, timeout, seq int) Point {
		sample, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Millisecond)
		defer cancel()
		s, err := netw.Probe(sample, target, 0)
		return Point{OK: s.Online, RTT: math.Round(s.MS*100) / 100, Unknown: err != nil || s.Unavailable, Method: method(s.Method)}
	})
}

func method(s string) string {
	switch s {
	case "ICMP", "系统 Ping", "TCP/80", "TCP/443", "TCP/554", "TCP":
		return s
	}
	return ""
}
func record(parent context.Context, c Config, onFrame func(Frame), probe probeFunc) (Report, error) {
	c, e := Normalize(c)
	if e != nil {
		return Report{}, e
	}
	r := Report{Config: c, Frames: []Frame{}}
	ctx, stop := context.WithTimeout(parent, time.Duration(c.DurationSec)*time.Second)
	defer stop()
	start := time.Now()
	period := time.Millisecond * time.Duration(c.IntervalMS)
	for round := 0; ; round++ {
		if ctx.Err() != nil {
			return r, parent.Err()
		}
		now := time.Now()
		f := Frame{At: now.UnixMilli(), ElapsedMS: now.Sub(start).Milliseconds(), Points: make([]Point, len(c.Targets))}
		var wg sync.WaitGroup
		for i, s := range c.Targets {
			if s == "" {
				f.Points[i].Unknown = true
				continue
			}
			wg.Add(1)
			go func(i int, target string) {
				defer wg.Done()
				f.Points[i] = probe(ctx, target, min(c.IntervalMS*9/10, 3000), round+1)
			}(i, s)
		}
		wg.Wait()
		if ctx.Err() != nil {
			return r, parent.Err()
		}
		f.Event = classify(c, f.Points)
		r.Frames = append(r.Frames, f)
		if onFrame != nil {
			copyFrame := f
			copyFrame.Points = append([]Point(nil), f.Points...)
			onFrame(copyFrame)
		}
		// Skip missed ticks rather than sending a burst after an overloaded frame.
		next := start.Add((time.Since(start)/period + 1) * period)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return r, parent.Err()
		case <-timer.C:
		}
	}
}
