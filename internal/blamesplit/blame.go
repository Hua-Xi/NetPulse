package blamesplit

import (
	"context"
	"crypto/tls"
	"errors"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"netpulse/internal/envcheck"
	"netpulse/internal/mtr"
	"netpulse/internal/ping"
	"netpulse/internal/probeclock"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Echo struct {
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	Mean     float64 `json:"meanMs"`
	Spread   float64 `json:"spreadMs"`
}
type Report struct {
	Target     string    `json:"target"`
	Interface  string    `json:"interface"`
	Gateway    string    `json:"gateway"`
	Local      Echo      `json:"local"`
	DNSMS      float64   `json:"dnsMs"`
	IPs        []string  `json:"ips"`
	Remote     Echo      `json:"remote"`
	Hops       []mtr.Hop `json:"hops"`
	TCPMS      float64   `json:"tcpMs"`
	TLSMS      float64   `json:"tlsMs"`
	TTFB       float64   `json:"ttfbMs"`
	HTTP       int       `json:"http"`
	Connected  bool      `json:"connected"`
	Error      string    `json:"error"`
	Conclusion string    `json:"conclusion"`
}
type endpoint struct{ host, port, website string }

func parse(raw string) (endpoint, error) {
	var v endpoint
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 || strings.ContainsAny(raw, "\r\n\x00") {
		return v, errors.New("请输入 IP、域名、URL 或 host:port")
	}
	full := strings.Contains(raw, "://")
	s := raw
	if !full {
		if net.ParseIP(raw) != nil && strings.Contains(raw, ":") {
			raw = "[" + raw + "]"
		}
		s = "https://" + raw
	}
	u, e := url.Parse(s)
	if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return v, errors.New("目标无效，仅接受 HTTP(S) 或普通主机地址")
	}
	v.host = u.Hostname()
	v.port = u.Port()
	if v.port == "" {
		v.port = "443"
		if u.Scheme == "http" {
			v.port = "80"
		}
	}
	n, e := strconv.Atoi(v.port)
	if e != nil || n < 1 || n > 65535 {
		return v, errors.New("端口无效")
	}
	if full || n == 443 || n == 80 {
		if !full && n == 80 {
			u.Scheme = "http"
		}
		u.Fragment = ""
		v.website = u.String()
	}
	return v, nil
}
func elapsed(t probeclock.Instant) float64 {
	return float64(probeclock.Since(t)) / float64(time.Millisecond)
}
func echo(ctx context.Context, host, source string) Echo {
	var v Echo
	lo, hi := 1e9, 0.
	for i := 1; i <= 3 && ctx.Err() == nil; i++ {
		s := ping.Probe(ctx, ping.Config{Target: host, Source: source, Protocol: "icmp", TimeoutMS: 500, IntervalMS: 100, TTL: 64, Size: 32}, i)
		v.Sent++
		if s.Status == "success" {
			v.Received++
			v.Mean += s.RTTMs
			lo = min(lo, s.RTTMs)
			hi = max(hi, s.RTTMs)
		}
	}
	if v.Received > 0 {
		v.Mean /= float64(v.Received)
		v.Spread = hi - lo
	}
	return v
}
func Judge(r Report) string {
	switch {
	case r.Local.Received > 0 && (r.Local.Spread >= 30 || r.Local.Received < r.Local.Sent):
		return "本地网关抖动或丢包，先核对电脑到网关这一段。"
	case len(r.IPs) == 0:
		return "目标地址没有解析成功，先核对域名和本机 DNS。"
	case !r.Connected:
		return "端口未连通，可能是服务未监听、链路故障或防火墙拦截。"
	case r.Error != "":
		return "TCP 已连通，TLS 或应用请求未完成。请查看具体错误。"
	case r.HTTP >= 500:
		return "网络已到达服务端，服务返回 5xx，优先检查应用和上游依赖。"
	case r.TTFB >= 800 && r.TCPMS < 150 && r.TLSMS < 300:
		return "连接与握手正常，后端首字节慢，优先核对服务端处理和上游等待。"
	case r.Remote.Sent > 0 && r.Remote.Received > 0 && r.Remote.Received < r.Remote.Sent:
		for _, h := range r.Hops {
			if h.Address != "*" && h.LossPct > 0 && !h.Reached {
				return "目标和中间跳均观察到丢包，疑似链路波动，建议持续 MTR 复核。"
			}
		}
		return "目标有间歇性丢包，请延长采样复核。"
	case r.HTTP >= 400:
		return "已收到 HTTP 错误响应，请核对地址、权限及业务配置。"
	default:
		return "网络和服务端响应正常，未发现故障。"
	}
}
func Run(parent context.Context, target string) (Report, error) {
	return diagnose(parent, target, envcheck.DefaultLink)
}
func diagnose(parent context.Context, target string, active func() (envcheck.Link, error)) (Report, error) {
	if err := parent.Err(); err != nil {
		return Report{}, err
	}
	v, e := parse(target)
	if e != nil {
		return Report{}, e
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	r := Report{Target: target}
	link, _ := active()
	r.Interface = link.Name
	r.Gateway = link.Gateway
	var wg sync.WaitGroup
	if link.Gateway != "" {
		wg.Add(1)
		go func() { defer wg.Done(); r.Local = echo(ctx, link.Gateway, link.Source) }()
	}
	start := probeclock.Now()
	if ip := net.ParseIP(v.host); ip != nil {
		r.IPs = []string{ip.String()}
	} else {
		r.IPs, e = net.DefaultResolver.LookupHost(ctx, v.host)
		r.DNSMS = elapsed(start)
	}
	if e == nil && len(r.IPs) > 0 {
		targetIP := r.IPs[0]
		source := ""
		if net.ParseIP(link.Source).To4() != nil {
			for _, candidate := range r.IPs {
				if ip := net.ParseIP(candidate); ip.To4() != nil && !ip.IsLoopback() {
					targetIP, source = candidate, link.Source
					break
				}
			}
		}
		wg.Add(2)
		go func() { defer wg.Done(); r.Remote = echo(ctx, targetIP, source) }()
		go func() {
			defer wg.Done()
			_ = mtr.Run(ctx, mtr.Config{Target: targetIP, Source: source, MaxHops: 8, Count: 2, IntervalMS: 100, TimeoutMS: 250, Size: 32}, func(s mtr.Snapshot) { r.Hops = append([]mtr.Hop(nil), s.Hops...) })
		}()
		d := net.Dialer{Timeout: 3 * time.Second}
		if source != "" {
			d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(source)}
		}
		addr := net.JoinHostPort(targetIP, v.port)
		if v.website == "" {
			t := probeclock.Now()
			var c net.Conn
			c, e = d.DialContext(ctx, "tcp", addr)
			r.TCPMS = elapsed(t)
			if e == nil {
				r.Connected = true
				c.Close()
			}
		} else {
			var timesMu sync.Mutex
			var tlsStart, sent probeclock.Instant
			var wroteHeaders bool
			var tcpMS, tlsMS, ttfb float64
			var connected bool
			tr := &http.Transport{DisableKeepAlives: true, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 4 * time.Second, DialContext: func(c context.Context, _, _ string) (net.Conn, error) {
				t := probeclock.Now()
				conn, err := d.DialContext(c, "tcp", addr)
				timesMu.Lock()
				tcpMS = elapsed(t)
				connected = err == nil
				timesMu.Unlock()
				return conn, err
			}}
			trace := &httptrace.ClientTrace{TLSHandshakeStart: func() { timesMu.Lock(); tlsStart = probeclock.Now(); timesMu.Unlock() }, TLSHandshakeDone: func(tls.ConnectionState, error) { timesMu.Lock(); tlsMS = elapsed(tlsStart); timesMu.Unlock() }, WroteHeaders: func() { timesMu.Lock(); sent = probeclock.Now(); wroteHeaders = true; timesMu.Unlock() }, GotFirstResponseByte: func() {
				timesMu.Lock()
				if wroteHeaders {
					ttfb = elapsed(sent)
				}
				timesMu.Unlock()
			}}
			req, _ := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), "GET", v.website, nil)
			resp, err := tr.RoundTrip(req)
			e = err
			if resp != nil {
				r.HTTP = resp.StatusCode
				resp.Body.Close()
			}
			tr.CloseIdleConnections()
			timesMu.Lock()
			r.TCPMS, r.TLSMS, r.TTFB, r.Connected = tcpMS, tlsMS, ttfb, connected
			timesMu.Unlock()
		}
	}
	wg.Wait()
	if parent.Err() != nil {
		return Report{}, parent.Err()
	}
	if e != nil {
		r.Error = diagnosticError(e, r.Connected)
	}
	r.Conclusion = Judge(r)
	r.roundTimings()
	return r, nil
}

func (r *Report) roundTimings() {
	for _, v := range []*float64{&r.Local.Mean, &r.Local.Spread, &r.Remote.Mean, &r.Remote.Spread, &r.DNSMS, &r.TCPMS, &r.TLSMS, &r.TTFB} {
		*v = math.Round(*v*1000) / 1000
	}
}
