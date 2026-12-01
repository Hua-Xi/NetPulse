package network

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type Stage struct {
	Name    string  `json:"name"`
	OK      bool    `json:"ok"`
	MS      float64 `json:"ms"`
	Detail  string  `json:"detail"`
	Status  string  `json:"status"`
	Summary string  `json:"summary"`
}
type Diagnosis struct {
	Stages []Stage `json:"stages"`
}

// Summary is safe for the public report. Detail can include target-specific data.
func stage(name, status string, ms float64, summary, detail string) Stage {
	if detail == "" {
		detail = summary
	}
	return Stage{Name: name, OK: status == "passed", MS: ms, Status: status, Summary: summary, Detail: detail}
}

func (n *Network) Diagnose(ctx context.Context, raw, gateway, dns string) (Diagnosis, error) {
	if gateway == "" {
		for _, a := range n.Links().Interfaces {
			if a.Gateway != "" {
				gateway = a.Gateway
				break
			}
		}
	}
	return n.DiagnoseOnLink(ctx, raw, gateway, dns, nil)
}

// DiagnoseOnLink honors a selected interface with no default gateway.
func (n *Network) DiagnoseOnLink(ctx context.Context, raw, gateway, dns string, servers []string) (Diagnosis, error) {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 4096 || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return Diagnosis{}, errors.New("请填写有效的 HTTP(S) 地址")
	}
	if p := u.Port(); p != "" {
		if _, e := net.LookupPort("tcp", p); e != nil {
			return Diagnosis{}, e
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d := Diagnosis{[]Stage{
		stage("网关", "skipped", 0, "未取得网关，已跳过", ""),
		stage("DNS", "not_run", 0, "未执行", ""),
		stage("TCP/TLS", "not_run", 0, "未执行", ""),
		stage("HTTP TTFB", "not_run", 0, "未执行", ""),
	}}
	if gateway != "" {
		if ip, err := netip.ParseAddr(gateway); err == nil {
			p := probeAddr(ctx, net.IPAddr{IP: net.IP(ip.AsSlice()), Zone: ip.Zone()}, 0)
			status, summary := "failed", "网关未回应"
			if p.Online {
				status, summary = "passed", "网关可达"
			} else if p.Unavailable {
				status, summary = "unavailable", "探测未完成"
			}
			d.Stages[0] = stage("网关", status, p.MS, summary, p.Method+" · "+p.Detail)
		} else {
			d.Stages[0] = stage("网关", "unavailable", 0, "网关地址无效", "")
		}
	}
	var ips []net.IPAddr
	serverName := u.Hostname()
	if ip, err := netip.ParseAddr(serverName); err == nil {
		ips = []net.IPAddr{{IP: net.IP(ip.AsSlice()), Zone: ip.Zone()}}
		serverName = ip.WithZone("").String()
		d.Stages[1] = stage("DNS", "skipped", 0, "目标为 IP，跳过域名查询", "")
	} else if servers != nil && len(servers) == 0 {
		d.Stages[1] = stage("DNS", "unavailable", 0, "当前网卡没有 DNS，无法检测域名。直连设备可改用 IP 地址。", "")
		return d, nil
	} else {
		t := time.Now()
		sub, stop := context.WithTimeout(ctx, 3*time.Second)
		if servers == nil {
			ips, e = n.lookup(sub, u.Hostname(), dns)
		} else {
			ips, e = n.resolveOn(sub, u.Hostname(), servers)
		}
		stop()
		if e != nil || len(ips) == 0 {
			d.Stages[1] = stage("DNS", "failed", elapsed(t), "域名解析失败，请核对 DNS 与网络", "")
			return d, nil
		}
		d.Stages[1] = stage("DNS", "passed", elapsed(t), "已解析目标域名", ips[0].IP.String())
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	t := time.Now()
	var conn net.Conn
	for _, addr := range ips {
		dial := net.Dialer{Timeout: 1500 * time.Millisecond}
		conn, e = dial.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), port))
		if e == nil {
			break
		}
	}
	if e != nil {
		d.Stages[2] = stage("TCP/TLS", "failed", elapsed(t), "TCP 连接失败", e.Error())
		return d, nil
	}
	defer conn.Close()
	end, _ := ctx.Deadline()
	conn.SetDeadline(end)
	wire := conn
	abort := context.AfterFunc(ctx, func() { _ = wire.Close() })
	defer abort()
	detail := "TCP 已连接，HTTP 明文连接，未使用 TLS"
	if u.Scheme == "https" {
		sec := tls.Client(conn, &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12})
		if e = sec.HandshakeContext(ctx); e != nil {
			d.Stages[2] = stage("TCP/TLS", "failed", elapsed(t), "TCP 已连接，TLS 握手失败", "TCP 已连接，TLS 握手失败："+e.Error())
			return d, nil
		}
		conn = sec
		detail = "TCP 已连接，TLS 握手及证书校验通过"
	}
	d.Stages[2] = stage("TCP/TLS", "passed", elapsed(t), detail, "")
	req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return d, e
	}
	req.Close = true
	if e = req.Write(conn); e != nil {
		d.Stages[3] = stage("HTTP TTFB", "failed", 0, "HTTP 请求未能发出", e.Error())
		return d, nil
	}
	t = time.Now()
	r := bufio.NewReader(conn)
	_, e = r.Peek(1)
	ms := elapsed(t)
	if e != nil {
		d.Stages[3] = stage("HTTP TTFB", "failed", ms, "等待首字节失败", "")
		return d, nil
	}
	// Only the status line is needed; keep remote response memory bounded.
	line, prefix, e := r.ReadLine()
	if e != nil || prefix || !strings.HasPrefix(string(line), "HTTP/1.") {
		d.Stages[3] = stage("HTTP TTFB", "failed", ms, "HTTP 状态行无效", "")
		return d, nil
	}
	var ver string
	var code int
	if _, e = fmt.Sscanf(string(line), "%s %d", &ver, &code); e != nil || code < 100 || code > 599 {
		d.Stages[3] = stage("HTTP TTFB", "failed", ms, "HTTP 状态码无效", "")
	} else {
		status := "passed"
		if code >= 400 {
			status = "failed"
		}
		d.Stages[3] = stage("HTTP TTFB", status, ms, fmt.Sprintf("HTTP %d，已收到首字节", code), "")
	}
	return d, nil
}
