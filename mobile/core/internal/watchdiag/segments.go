// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"sort"
	"sync"
	"time"
)

const (
	Access   = "本侧接入"
	Platform = "汇聚 / 平台"
	Core     = "对侧核心"
)

type Target struct {
	IP    string `json:"ip"`
	Group string `json:"group"`
}
type Point struct {
	OK      bool
	Unknown bool
	RTT     float64
}
type Frame []Point
type Group struct {
	Name     string  `json:"name"`
	Attempts int     `json:"attempts"`
	Loss     float64 `json:"loss"`
	P95      float64 `json:"p95"`
	Replies  int     `json:"replies"`
}

type Segment struct {
	Groups  []Group `json:"groups"`
	Rounds  int     `json:"rounds"`
	Verdict string  `json:"verdict"`
	Bad     bool    `json:"bad"`
}

func PrivateIP(raw string) bool {
	ip, e := netip.ParseAddr(raw)
	return e == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func validTargets(targets []Target) error {
	if len(targets) < 1 || len(targets) > 24 {
		return errors.New("请填写 1–24 个分段 IPv4 目标")
	}
	seen := map[string]bool{}
	for _, t := range targets {
		if !PrivateIP(t.IP) || seen[t.IP] || t.Group != Access && t.Group != Platform && t.Group != Core {
			return errors.New("分段目标须为不同的局域网 IPv4，且每个目标要有位置分组")
		}
		seen[t.IP] = true
	}
	return nil
}

func Analyze(targets []Target, frames []Frame) Segment {
	names := []string{Access, Platform, Core}
	r := Segment{Rounds: len(frames), Verdict: "分段样本不足，先补齐有代表性的探测点。"}
	type value struct {
		count  int
		delays []float64
	}
	values := map[string]*value{Access: {}, Platform: {}, Core: {}}
	matched := 0
	for _, frame := range frames {
		unstable := map[string]bool{}
		for idx, p := range frame {
			if idx >= len(targets) || p.Unknown {
				continue
			}
			group := targets[idx].Group
			v := values[group]
			if v == nil {
				continue
			}
			v.count++
			if p.OK {
				v.delays = append(v.delays, p.RTT)
			}
			if !p.OK || p.RTT > 80 {
				unstable[group] = true
			}
		}
		if len(unstable) == 3 {
			matched++
		}
	}
	for _, name := range names {
		v := values[name]
		g := Group{Name: name, Attempts: v.count, Replies: len(v.delays)}
		if v.count > 0 {
			g.Loss = 100 * float64(v.count-g.Replies) / float64(v.count)
		}
		if g.Replies > 0 {
			sort.Float64s(v.delays)
			g.P95 = v.delays[int(math.Ceil(.95*float64(len(v.delays))))-1]
		}
		r.Groups = append(r.Groups, g)
	}
	if len(frames) < 30 {
		return r
	}
	a, b, c := r.Groups[0], r.Groups[1], r.Groups[2]
	switch {
	case matched >= 3 && matched*10 >= len(frames):
		r.Verdict, r.Bad = "三段多次同时出现高延迟或丢包。检查本机网卡、接入交换机负载，以及广播风暴或 ARP 冲突。", true
	case a.Attempts > 0 && a.Loss > 1:
		r.Verdict, r.Bad = "本侧接入丢包超过 1%。先核对接入交换机上行光口协商速率，以及本地监控码流负载。", true
	case a.Attempts > 0 && b.Attempts > 0 && c.Attempts > 0 && a.Loss <= 1 && b.Loss <= 1 && c.Loss > 1:
		r.Verdict, r.Bad = "丢包集中在对侧核心。请排查汇聚到核心互联与对侧接入上行。", true
	case b.Attempts > 0 && b.Loss > 1:
		r.Verdict, r.Bad = "汇聚或平台有丢包。对照平台负载和汇聚口，核对是否有多台设备在同时受影响。", true
	case a.Replies > 0 && b.Replies > 0 && c.Replies > 0:
		r.Verdict = "本轮分段采样未见明显丢包。"
	}
	return r
}

type Echo func(context.Context, string) Point

func sample(ctx context.Context, targets []Target, echo Echo) []Frame {
	var frames []Frame
	origin := time.Now()
	for round := range 30 {
		start := origin.Add(time.Duration(round) * 500 * time.Millisecond)
		timer := time.NewTimer(max(0, time.Until(start)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return frames
		case <-timer.C:
		}
		frame := probeRound(ctx, targets, echo)
		if ctx.Err() != nil {
			return frames
		}
		frames = append(frames, frame)
	}
	return frames
}

func probeRound(ctx context.Context, targets []Target, echo Echo) Frame {
	frame := make(Frame, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func() {
			defer wg.Done()
			probe, cancel := context.WithTimeout(ctx, 450*time.Millisecond)
			defer cancel()
			frame[i] = echo(probe, t.IP)
		}()
	}
	wg.Wait()
	return frame
}
