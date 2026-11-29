package ping

import (
	"context"
	"net"
	"net/url"
	"strconv"
	"time"
)

// Family comparison runs once per user-started session, outside measured RTT.
// HTTP and DNS contacts are constrained to the selected service. Looking up
// a DNS answer's local route only opens a UDP socket and sends no payload.
func routeTo(ctx context.Context, ip net.IP) bool {
	d := net.Dialer{}
	c, err := d.DialContext(ctx, "udp", net.JoinHostPort(ip.String(), "443"))
	if err != nil {
		return false
	}
	c.Close()
	return true
}
func familyHint(ctx context.Context, c Config, first Sample, probe func(context.Context, Config, Sample) Sample, route func(context.Context, net.IP) bool) string {
	if c.Protocol != "dns" && c.Protocol != "http" {
		return ""
	}
	limited, cancel := context.WithTimeout(ctx, min(900*time.Millisecond, time.Duration(c.TimeoutMS)*time.Millisecond))
	defer cancel()
	if c.alternateV6 != "" {
		alt := c
		alt.Address = c.alternateV6
		// A plain TCP handshake compares the same HTTP endpoint's transport without
		// replaying the GET request or changing the user's statistics.
		if c.Protocol == "http" {
			p := httpPort(c.Target)
			if p == 0 {
				return ""
			}
			alt.Protocol = "tcp"
			alt.Port = p
		}
		v := probe(limited, alt, Sample{Address: alt.Address, Target: alt.Target, Protocol: alt.Protocol})
		if ctx.Err() == nil && (v.Status == "timeout" || v.Status == "unreachable") {
			return "疑似 IPv6 半通导致打开慢。同一目标 IPv4 已响应，IPv6 对照连接未成功；请核对 IPv6 路由及防火墙。"
		}
		return ""
	}
	if c.Protocol != "dns" || (c.DNSType != "A" && c.DNSType != "AAAA") {
		return ""
	}
	other := c
	other.DNSType = "AAAA"
	if c.DNSType == "AAAA" {
		other.DNSType = "A"
	}
	sibling := probe(limited, other, Sample{Target: c.Target, Address: c.Address, Protocol: c.Protocol})
	if sibling.Status != "success" || limited.Err() != nil {
		return ""
	}
	var v4, v6 net.IP
	for _, list := range [][]string{first.Answers, sibling.Answers} {
		for _, answer := range list {
			ip := net.ParseIP(answer)
			if ip == nil {
				continue
			}
			if ip.To4() != nil {
				v4 = ip
			} else {
				v6 = ip
			}
		}
	}
	if v4 != nil && v6 != nil && route(limited, v4) && !route(limited, v6) && limited.Err() == nil {
		return "疑似 IPv6 半通导致打开慢。DNS 返回 A 和 AAAA 记录，本机可选出 IPv4 出口，但未找到到该 IPv6 地址的可用出口。"
	}
	return ""
}

func httpPort(target string) int {
	u, e := url.Parse(target)
	if e != nil {
		return 0
	}
	if p := u.Port(); p != "" {
		n, _ := strconv.Atoi(p)
		return n
	}
	if u.Scheme == "https" {
		return 443
	}
	return 80
}
