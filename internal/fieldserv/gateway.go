package fieldserv

import (
	"context"
	"errors"
	"fmt"
	"net"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/speedtest"
	"sort"
	"strings"
	"time"
)

func guardGateways(index int) ([]string, error) {
	if index < 1 {
		return nil, errors.New("请选择要盯的网卡")
	}
	var ips []string
	for ip := range envcheck.Gateways(index) {
		if v := net.ParseIP(ip); v != nil && v.To4() != nil && !v.IsUnspecified() {
			ips = append(ips, ip)
		}
	}
	if len(ips) == 0 {
		return nil, errors.New("这张网卡没有 IPv4 网关，请检查接线或选其他网卡")
	}
	sort.Strings(ips)
	return ips, nil
}

type gatewayChange struct{ ip, level, detail string }
type gatewaySeen map[string]string

func (seen gatewaySeen) observe(gateways []string, neighbors map[string]string) []gatewayChange {
	var out []gatewayChange
	for _, ip := range gateways {
		m, err := net.ParseMAC(neighbors[ip])
		if err != nil || len(m) != 6 || m[0]&1 != 0 || m.String() == "00:00:00:00:00:00" {
			continue
		}
		mac := m.String()
		old := seen[ip]
		if mac == old {
			continue
		}
		level, text := "Info", "首次看到网关 MAC "+mac
		if old != "" {
			level = "Error"
			text = fmt.Sprintf("同一网关 IP 的 MAC 从 %s 变为 %s。请核对网关主备切换、撞 IP 或 ARP 欺骗。", old, mac)
		}
		out = append(out, gatewayChange{ip, level, text})
		seen[ip] = mac
	}
	return out
}

// CheckGatewayARP is a short observation of this interface's neighbor cache.
// An unchanged cache cannot establish that no spoofed packets crossed the wire.
func CheckGatewayARP(ctx context.Context, index int) (string, string) {
	ips, e := guardGateways(index)
	if e != nil {
		return "yellow", e.Error()
	}
	seen := gatewaySeen{}
	var details []string
	for i := 0; i < 2; i++ {
		neighbors, e := envcheck.ARPForInterface(ctx, index)
		if e != nil {
			return "yellow", e.Error()
		}
		for _, ev := range seen.observe(ips, neighbors) {
			details = append(details, ev.ip+" "+ev.detail)
			if ev.level == "Error" {
				return "red", strings.Join(details, "；")
			}
		}
		if i == 0 {
			select {
			case <-ctx.Done():
				return "yellow", "检查已停止"
			case <-time.After(time.Second):
			}
		}
	}
	if len(seen) == 0 {
		return "yellow", "当前网关还没有邻居缓存，可先 Ping 网关再复测"
	}
	return "green", strings.Join(details, "；") + "；两次读取间未见变化"
}

func (s *Service) watchGateway(ctx context.Context, c Config, ips []string) {
	seen := gatewaySeen{}
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	lastAlert := time.Time{}
	lastDNS := time.Time{}
	lastErr := ""
	report := func(ev gatewayChange) {
		s.log(ev.level, ev.ip, ev.detail, false)
		if ev.level == "Error" && s.onAlert != nil && time.Since(lastAlert) >= time.Minute {
			lastAlert = time.Now()
			if err := s.onAlert(ctx, "网关 "+ev.ip+" · "+ev.detail); err != nil && ctx.Err() == nil {
				s.log("Warn", ev.ip, "写入巡检记录或发送系统通知失败："+err.Error(), false)
			}
		}
		if ev.level != "Error" || !c.CompareDNS || time.Since(lastDNS) < time.Minute {
			return
		}
		lastDNS = time.Now()
		sub, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		results, e := speedtest.DNS(sub, "www.baidu.com")
		if e != nil {
			s.log("Warn", ev.ip, "DNS 对照失败："+e.Error(), false)
			return
		}
		for _, r := range results {
			s.log("Info", ev.ip, "www.baidu.com · "+r.Source+" "+strings.Join(r.IPs, ", ")+" "+r.Note, false)
		}
	}
	wires := make(chan gatewayChange, 32)
	if discovery.PassiveAvailable() {
		done := make(chan struct{})
		defer func() { <-done }()
		go func() {
			defer close(done)
			wire := gatewaySeen{}
			err := discovery.ObserveARP(ctx, c.Interface, func(ip, mac string) {
				for _, gw := range ips {
					if gw != ip {
						continue
					}
					for _, ev := range wire.observe([]string{ip}, map[string]string{ip: mac}) {
						ev.detail = "ARP 报文：" + ev.detail
						select {
						case wires <- ev:
						case <-ctx.Done():
						}
					}
				}
			})
			if err != nil && ctx.Err() == nil {
				s.log("Warn", "", "无法监听 ARP 报文，继续检查网关缓存："+err.Error(), false)
			}
		}()
	}
	sample := func() {
		neighbors, err := envcheck.ARPForInterface(ctx, c.Interface)
		if err != nil {
			if ctx.Err() == nil && err.Error() != lastErr {
				s.log("Warn", "", "读取邻居表失败："+err.Error(), false)
			}
			lastErr = err.Error()
			return
		}
		lastErr = ""
		for _, ev := range seen.observe(ips, neighbors) {
			report(ev)
		}
	}
	s.log("Info", strings.Join(ips, ", "), "开始观察这张网卡的网关，每两秒检查一次邻居缓存", false)
	sample()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-wires:
			report(ev)
		case <-tick.C:
			sample()
		}
	}
}
