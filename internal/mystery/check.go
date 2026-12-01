// Package mystery collects bounded, read-only evidence for common office network failures.
package mystery

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type Request struct {
	Mode      string `json:"mode"`
	Target    string `json:"target"`
	ErrorCode string `json:"errorCode"`
}
type Finding struct {
	Area   string `json:"area"`
	Title  string `json:"title"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}
type Session struct {
	Path string `json:"path"`
}
type Report struct {
	Findings  []Finding `json:"findings"`
	Sessions  []Session `json:"sessions"`
	ElapsedMs int64     `json:"elapsedMs"`
}

func validHost(h string) bool {
	if a, e := netip.ParseAddr(h); e == nil {
		return a.Zone() == "" && !a.IsUnspecified() && !a.IsMulticast()
	}
	if len(h) == 0 || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if len(l) == 0 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range strings.ToLower(l) {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}
func Check(ctx context.Context, q Request) (Report, error) {
	start := time.Now()
	q.Target = strings.TrimSpace(q.Target)
	if q.Target != "" && !validHost(q.Target) {
		return Report{}, errors.New("请填写单个主机名或 IP，不要带账号、路径或端口")
	}
	if q.ErrorCode != "" && q.ErrorCode != "1219" && q.ErrorCode != "0x000004c3" {
		return Report{}, errors.New("共享冲突错误码仅接受 1219，也可以留空")
	}
	if q.Mode == "" {
		q.Mode = "all"
	}
	var jobs []func(context.Context) Report
	if q.Mode == "smb" || q.Mode == "power" || q.Mode == "all" {
		jobs = append(jobs, func(ctx context.Context) Report { return local(ctx, q) })
	}
	if q.Mode == "smb" || q.Mode == "all" {
		jobs = append(jobs, func(ctx context.Context) Report {
			f := Finding{"smb", "共享端口", "unmeasured", "填写共享主机名或 IP 后可检查 445 端口"}
			if q.Target != "" {
				if _, err := dialTimed(ctx, "tcp", net.JoinHostPort(q.Target, "445")); err != nil {
					f.Level = "warn"
					f.Detail = "445 连接失败，先核对目标、文件共享服务与入站规则"
				} else {
					f.Level = "ok"
					f.Detail = "445 端口能连通，继续核对共享权限与登录会话"
				}
			}
			return Report{Findings: []Finding{f}}
		})
	}
	if q.Mode == "ipv6" || q.Mode == "all" {
		jobs = append(jobs, func(ctx context.Context) Report {
			h := q.Target
			if h == "" {
				h = "www.baidu.com"
			}
			return dualStack(ctx, h, net.DefaultResolver.LookupIP, dialTimed)
		})
	}
	if q.Mode == "ncsi" || q.Mode == "all" {
		jobs = append(jobs, ncsi)
	}
	if len(jobs) == 0 {
		return Report{}, errors.New("请选择共享、双栈、网卡节能或联网图标检查")
	}
	results := make([]Report, len(jobs))
	var wg sync.WaitGroup
	for i, run := range jobs {
		wg.Add(1)
		go func() { defer wg.Done(); results[i] = run(ctx) }()
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Report{}, err
	}
	out := Report{Findings: []Finding{}, Sessions: []Session{}, ElapsedMs: time.Since(start).Milliseconds()}
	for _, r := range results {
		out.Findings = append(out.Findings, r.Findings...)
		out.Sessions = append(out.Sessions, r.Sessions...)
	}
	return out, nil
}

func dialTimed(ctx context.Context, network, endpoint string) (time.Duration, error) {
	start := time.Now()
	conn, e := (&net.Dialer{Timeout: 2500 * time.Millisecond}).DialContext(ctx, network, endpoint)
	if e == nil {
		conn.Close()
	}
	return time.Since(start), e
}

type family struct {
	resolved, ok, timedOut bool
	ms                     int64
	detail                 string
}

func dualStack(ctx context.Context, host string, lookup func(context.Context, string, string) ([]net.IP, error), dial func(context.Context, string, string) (time.Duration, error)) Report {
	if _, e := netip.ParseAddr(host); e == nil {
		return Report{Findings: []Finding{{"ipv6", "双栈对照", "info", "请填同一个有 A 和 AAAA 记录的域名，单个 IP 无法做双栈对照"}}}
	}
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	var states [2]family
	var wg sync.WaitGroup
	for i, version := range []string{"4", "6"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := &states[i]
			ips, e := lookup(ctx, "ip"+version, host+".")
			if e != nil || len(ips) == 0 {
				s.detail = "未取得对应地址"
				return
			}
			s.resolved = true
			// Dial the resolved addresses in order, sharing one deadline across both families.
			start := time.Now()
			for _, ip := range ips {
				_, e = dial(ctx, "tcp"+version, net.JoinHostPort(ip.String(), "443"))
				if e == nil {
					s.ok = true
					break
				}
				var n net.Error
				if errors.As(e, &n) && n.Timeout() {
					s.timedOut = true
				}
				if ctx.Err() != nil {
					break
				}
			}
			s.ms = time.Since(start).Milliseconds()
			s.detail = fmt.Sprintf("443 连接耗时 %d ms", s.ms)
			if !s.ok {
				s.detail = fmt.Sprintf("443 未连通，等待 %d ms", s.ms)
			}
		}()
	}
	wg.Wait()
	r := Report{}
	for i, s := range states {
		lvl := "info"
		if s.ok {
			lvl = "ok"
		} else if s.resolved {
			lvl = "warn"
		}
		r.Findings = append(r.Findings, Finding{"ipv6", []string{"IPv4", "IPv6"}[i], lvl, s.detail})
	}
	if states[0].ok && states[1].resolved && !states[1].ok {
		detail := "目标有 IPv6 地址，但 IPv6 连接失败；请对照网关、运营商和目标监听情况"
		if states[1].timedOut {
			detail = "IPv4 能连，IPv6 超时，疑似 IPv6 路由黑洞；换另一个双栈站点交叉验证"
		}
		r.Findings = append(r.Findings, Finding{"ipv6", "双栈差异", "warn", detail})
	}
	return r
}

type probeResult struct {
	ok     bool
	detail string
}

func ncsi(ctx context.Context) Report {
	ctx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	var wg sync.WaitGroup
	var web, dns, reference probeResult
	target, expected, policy := ncsiDefaults()
	wg.Add(3)
	go func() {
		defer wg.Done()
		tr := &http.Transport{DisableKeepAlives: true}
		defer tr.CloseIdleConnections()
		c := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
		if e != nil {
			return
		}
		res, e := c.Do(req)
		if e != nil {
			web.detail = "微软检测页访问失败"
			return
		}
		defer res.Body.Close()
		b, e := io.ReadAll(io.LimitReader(res.Body, 128))
		web.ok = e == nil && res.StatusCode == 200 && string(b) == expected
		web.detail = fmt.Sprintf("HTTP %d，正文与预期", res.StatusCode)
		if web.ok {
			web.detail += "相符"
		} else {
			web.detail += "不符，留意网页登录或代理改写"
		}
	}()
	go func() {
		defer wg.Done()
		ips, _ := net.DefaultResolver.LookupIP(ctx, "ip4", "dns.msftncsi.com.")
		for _, ip := range ips {
			if ip.String() == "131.107.255.255" {
				dns.ok = true
			}
		}
		if dns.ok {
			dns.detail = "微软检测域名返回预期地址"
		} else {
			dns.detail = "未收到微软预期的 IPv4 解析结果"
		}
	}()
	go func() {
		defer wg.Done()
		d := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12}}
		c, e := d.DialContext(ctx, "tcp", "www.baidu.com:443")
		reference.ok = e == nil
		if e == nil {
			c.Close()
			reference.detail = "百度 HTTPS 握手成功"
		} else {
			reference.detail = "百度 HTTPS 握手未成功"
		}
	}()
	wg.Wait()
	return ncsiReport(web, dns, reference, policy)
}

func ncsiReport(web, dns, reference probeResult, policy string) Report {
	r := Report{}
	for i, p := range []probeResult{web, dns, reference} {
		level := "warn"
		if p.ok {
			level = "ok"
		}
		r.Findings = append(r.Findings, Finding{"ncsi", []string{"微软联网检测页", "检测域名", "独立外网站点"}[i], level, p.detail})
	}
	if policy != "" {
		r.Findings = append(r.Findings, Finding{"ncsi", "系统检测设置", "info", policy})
	}
	if reference.ok && (!web.ok || !dns.ok) {
		r.Findings = append(r.Findings, Finding{"ncsi", "联网图标可能误报", "warn", "能连外站，但微软默认检测没通过。若系统显示无 Internet，请对照代理、企业探测策略和网页登录"})
	}
	return r
}

func validShare(path string) bool {
	if len(path) > 512 || !strings.HasPrefix(path, `\\`) {
		return false
	}
	p := strings.Split(strings.TrimPrefix(path, `\\`), `\`)
	if len(p) != 2 || !validHost(p[0]) || p[1] == "" || p[1] == "." || p[1] == ".." {
		return false
	}
	return !strings.ContainsAny(p[1], "*/?:\"<>|\x00\r\n")
}
func Disconnect(ctx context.Context, path string, confirmed bool) error {
	if !confirmed {
		return errors.New("请先确认断开所选共享，正在使用的共享文件可能受影响")
	}
	if !validShare(path) {
		return errors.New("请从列表中选择单个共享连接")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return disconnect(ctx, path)
}
