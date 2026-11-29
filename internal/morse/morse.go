package morse

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/ping"
	"time"
)

type Result struct {
	Sent    int `json:"sent"`
	Replies int `json:"replies"`
}

func lit(elapsed time.Duration) bool {
	t := elapsed.Milliseconds() % 3400
	return t < 1200 || t >= 1800 && t < 2200
}
func onLink(p netip.Prefix, ip netip.Addr) bool {
	if !ip.Is4() || !p.Contains(ip) || ip == p.Addr() || ip.IsLoopback() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if p.Bits() >= 31 {
		return true
	}
	a := ip.As4()
	next := ip.Next()
	return ip != p.Masked().Addr() && a != [4]byte{255, 255, 255, 255} && p.Contains(next)
}
func Run(ctx context.Context, index int, target string, seconds int) (Result, error) {
	ip, e := netip.ParseAddr(target)
	if e != nil || seconds < 1 || seconds > 60 {
		return Result{}, errors.New("请输入同网段单个 IPv4 地址，时长为 1–60 秒")
	}
	i, e := net.InterfaceByIndex(index)
	if e != nil {
		return Result{}, e
	}
	addrs, e := i.Addrs()
	if e != nil {
		return Result{}, e
	}
	for _, a := range addrs {
		p, e := netip.ParsePrefix(a.String())
		if e == nil && onLink(p, ip) {
			return pulses(ctx, time.Duration(seconds)*time.Second, func(ctx context.Context, seq int) bool {
				s := ping.Probe(ctx, ping.Config{Protocol: "icmp", Target: target, Source: p.Addr().String(), Size: 32, TTL: 1, TimeoutMS: 75, Count: 1}, seq)
				return s.Status == "success"
			}), nil
		}
	}
	return Result{}, errors.New("目标须在所选网卡的直连网段内")
}
func pulses(parent context.Context, d time.Duration, send func(context.Context, int) bool) Result {
	ctx, cancel := context.WithTimeout(parent, d)
	defer cancel()
	start := time.Now()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	var r Result
	for {
		select {
		case <-ctx.Done():
			return r
		case <-ticker.C:
			if ctx.Err() == nil && lit(time.Since(start)) {
				r.Sent++
				if send(ctx, r.Sent) {
					r.Replies++
				}
			}
		}
	}
}
