// Package ping provides bounded, cancellable probes without invoking shell commands.
package ping

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"netpulse/internal/probeclock"
)

// MaxInFlight accommodates 100 ordinary probes at the minimum 50ms spacing and
// maximum 5s timeout, with headroom for completion scheduling. Auxiliary TCP
// checks can keep slots occupied longer; overload is coalesced without a queue.
const MaxInFlight = 128

type Config struct {
	Target          string `json:"target"`
	Protocol        string `json:"protocol"`
	Port            int    `json:"port"`
	Count           int    `json:"count"`
	IntervalMS      int    `json:"intervalMs"`
	TimeoutMS       int    `json:"timeoutMs"`
	Size            int    `json:"size"`
	TTL             int    `json:"ttl"`
	TOS             int    `json:"tos"`
	DF              bool   `json:"df"`
	Source          string `json:"source"`
	Address         string `json:"-"`
	ReverseDNS      bool   `json:"reverseDns"`
	AutoTCPFallback bool   `json:"autoTcpFallback"`
	FallbackPorts   []int  `json:"fallbackPorts,omitempty"`
	FallbackAfter   int    `json:"fallbackAfter"`
	UDPPayload      string `json:"udpPayload,omitempty"`
	DNSName         string `json:"dnsName,omitempty"`
	DNSType         string `json:"dnsType,omitempty"`
	Keyword         string `json:"keyword,omitempty"`
	compareFamilies bool
	alternateV6     string
	resolveMS       float64
}

type Sample struct {
	DualStackHint  string   `json:"dualStackHint,omitempty"`
	Seq            int      `json:"seq"`
	Target         string   `json:"target"`
	Address        string   `json:"address"`
	Protocol       string   `json:"protocol"`
	Status         string   `json:"status"`
	RTTMs          float64  `json:"rttMs"`
	Time           string   `json:"time"`
	Error          string   `json:"error"`
	Cause          string   `json:"cause,omitempty"`
	Advice         string   `json:"advice,omitempty"`
	Code           uint32   `json:"code"`
	TTL            int      `json:"ttl"`
	HTTPStatus     int      `json:"httpStatus,omitempty"`
	DNSMs          float64  `json:"dnsMs,omitempty"`
	TCPMs          float64  `json:"tcpMs,omitempty"`
	TLSMs          float64  `json:"tlsMs,omitempty"`
	TTFBMs         float64  `json:"ttfbMs,omitempty"`
	TotalMs        float64  `json:"totalMs,omitempty"`
	CertIssuer     string   `json:"certIssuer,omitempty"`
	CertDays       int      `json:"certDays"`
	KeywordMatched *bool    `json:"keywordMatched,omitempty"`
	BodyTruncated  bool     `json:"bodyTruncated,omitempty"`
	Hostname       string   `json:"hostname,omitempty"`
	Answers        []string `json:"answers,omitempty"`
	Fallback       bool     `json:"fallback,omitempty"`
	FallbackPort   int      `json:"fallbackPort,omitempty"`
	FallbackStatus string   `json:"fallbackStatus,omitempty"`
	FallbackRTTMs  float64  `json:"fallbackRttMs,omitempty"`
	Responded      bool     `json:"responded"`
}

type Stats struct {
	Sent      int     `json:"sent"`
	Received  int     `json:"received"`
	Lost      int     `json:"lost"`
	LossPct   float64 `json:"lossPercent"`
	MinMs     float64 `json:"minMs"`
	MaxMs     float64 `json:"maxMs"`
	AvgMs     float64 `json:"avgMs"`
	JitterMs  float64 `json:"jitterMs"`
	P95Ms     float64 `json:"p95Ms"`
	last      float64
	jitterSum float64
	recent    []float64
}

// Update excludes cancelled probes from the loss denominator. Jitter is the mean
// absolute difference between successive successful samples, including across loss.
// A Stats value belongs to one runner; callers must synchronize shared access.
func (s *Stats) Update(p Sample) {
	if p.Status == "cancelled" {
		return
	}
	s.Sent++
	if p.Status == "success" {
		s.Received++
		if s.Received == 1 {
			s.MinMs, s.MaxMs = p.RTTMs, p.RTTMs
		} else {
			s.MinMs = math.Min(s.MinMs, p.RTTMs)
			s.MaxMs = math.Max(s.MaxMs, p.RTTMs)
			s.jitterSum += math.Abs(p.RTTMs - s.last)
			s.JitterMs = s.jitterSum / float64(s.Received-1)
		}
		s.AvgMs += (p.RTTMs - s.AvgMs) / float64(s.Received)
		s.last = p.RTTMs
		if len(s.recent) == 4096 {
			copy(s.recent, s.recent[1:])
			s.recent = s.recent[:4095]
		}
		s.recent = append(s.recent, p.RTTMs)
		ordered := append([]float64(nil), s.recent...)
		sort.Float64s(ordered)
		s.P95Ms = ordered[int(math.Ceil(float64(len(ordered))*.95))-1]
	}
	s.Lost = s.Sent - s.Received
	s.LossPct = float64(s.Lost) * 100 / float64(s.Sent)
}

func (c Config) Normalize() Config {
	c.Target = strings.TrimSpace(c.Target)
	c.Source = strings.TrimSpace(c.Source)
	c.Protocol = strings.ToLower(strings.TrimSpace(c.Protocol))
	if c.Protocol == "" {
		c.Protocol = "icmp"
	}
	if c.IntervalMS == 0 {
		c.IntervalMS = 1000
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = 1000
	}
	if c.TTL == 0 {
		c.TTL = 64
	}
	if c.Size == 0 {
		c.Size = 32
	}
	if c.Port == 0 {
		c.Port = 80
		if c.Protocol == "dns" {
			c.Port = 53
		}
		if c.Protocol == "udp" {
			c.Port = 7
		}
	}
	if c.FallbackAfter == 0 {
		c.FallbackAfter = 3
	}
	if len(c.FallbackPorts) == 0 {
		c.FallbackPorts = []int{80, 443, 22, 3389}
	}
	if c.DNSName == "" {
		c.DNSName = "example.com"
	}
	if c.DNSType == "" {
		c.DNSType = "A"
	}
	c.DNSType = strings.ToUpper(c.DNSType)
	return c
}

func Validate(c Config) error {
	c = c.Normalize()
	if c.Target == "" || len(c.Target) > 2048 || strings.ContainsAny(c.Target, "\x00\r\n") {
		return errors.New("请输入有效目标 IP、主机名或 HTTP URL")
	}
	if c.Protocol != "icmp" && c.Protocol != "tcp" && c.Protocol != "http" && c.Protocol != "udp" && c.Protocol != "dns" {
		return errors.New("请选择 ICMP、TCP、HTTP、UDP 或 DNS 协议")
	}
	if c.Count < 0 || c.Count > 100000 {
		return errors.New("探测次数必须在 0–100000 之间（0 为连续）")
	}
	if c.IntervalMS < 50 || c.IntervalMS > 60000 {
		return errors.New("探测间隔必须在 50–60000 毫秒之间")
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 5000 {
		return errors.New("超时必须在 100–5000 毫秒之间")
	}
	if c.Size < 1 || c.Size > 65500 {
		return errors.New("ICMP 载荷必须在 1–65500 字节之间")
	}
	if c.TTL < 1 || c.TTL > 255 || c.TOS < 0 || c.TOS > 255 {
		return errors.New("TTL 必须为 1–255，TOS 必须为 0–255")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("TCP 端口必须在 1–65535 之间")
	}
	if c.Protocol != "icmp" && (c.DF || c.TOS != 0 || c.TTL != 64 || c.Size != 32) {
		return errors.New("载荷大小、TTL、TOS 和 DF 仅适用于 ICMP；请恢复默认值后切换协议")
	}
	if c.FallbackAfter < 1 || c.FallbackAfter > 100 {
		return errors.New("自动回退阈值必须为 1–100 次")
	}
	if len(c.FallbackPorts) > 16 {
		return errors.New("自动回退最多配置 16 个端口")
	}
	for _, p := range c.FallbackPorts {
		if p < 1 || p > 65535 {
			return errors.New("自动回退端口无效")
		}
	}
	if len(c.UDPPayload) > 4096 {
		return errors.New("UDP 载荷不能超过 4096 字节")
	}
	if c.Protocol == "dns" {
		if len(c.DNSName) > 253 || strings.ContainsAny(c.DNSName, "\x00\r\n \t") {
			return errors.New("DNS 查询名无效")
		}
		switch c.DNSType {
		case "A", "AAAA", "TXT", "MX", "NS", "PTR":
		default:
			return errors.New("DNS 类型支持 A、AAAA、TXT、MX、NS、PTR")
		}
	}
	if len(c.Keyword) > 4096 {
		return errors.New("HTTP 关键字不能超过 4096 字节")
	}
	if c.Source != "" {
		if !isLiteralIP(c.Source) {
			return errors.New("源地址必须是本机 IP 地址，可附 IPv6 区域编号")
		}
		if _, err := net.ResolveIPAddr("ip", c.Source); err != nil {
			return errors.New("源地址必须是本机 IP 地址，可附 IPv6 区域编号")
		}
	}
	if c.Protocol == "http" {
		u, e := url.Parse(c.Target)
		if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
			return errors.New("HTTP 目标应为不含用户名密码的 http:// 或 https:// URL")
		}
		if p := u.Port(); p != "" {
			n, e := strconv.Atoi(p)
			if e != nil || n < 1 || n > 65535 {
				return errors.New("HTTP URL 端口无效")
			}
		}
	} else if strings.ContainsAny(c.Target, "/\\ \t") || (strings.Contains(c.Target, ":") && !isLiteralIP(c.Target)) {
		return errors.New("ICMP/TCP 目标只能填写 IP 或主机名，端口请单独设置")
	}
	return nil
}

func isLiteralIP(host string) bool {
	host, _, _ = strings.Cut(host, "%")
	return net.ParseIP(host) != nil
}

// Resolve fixes a target address for a run, keeping DNS out of RTT measurements.
// IPv4 is preferred for a dual stack name unless the source address forces IPv6.
func Resolve(ctx context.Context, c Config) (Config, error) {
	resolveStart := probeclock.Now()
	c = c.Normalize()
	if err := Validate(c); err != nil {
		return c, err
	}
	host := c.Target
	if c.Protocol == "http" {
		u, _ := url.Parse(host)
		host = u.Hostname()
	}
	var addresses []net.IPAddr
	if isLiteralIP(host) {
		a, e := net.ResolveIPAddr("ip", host)
		if e != nil {
			return c, e
		}
		addresses = []net.IPAddr{*a}
	} else {
		dnsCtx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutMS)*time.Millisecond)
		defer cancel()
		var err error
		addresses, err = net.DefaultResolver.LookupIPAddr(dnsCtx, host)
		if err != nil {
			return c, fmt.Errorf("目标名称解析失败：%w", err)
		}
	}
	var source *net.IPAddr
	if c.Source != "" {
		source, _ = net.ResolveIPAddr("ip", c.Source)
	}
	var selected *net.IPAddr
	for i := range addresses {
		a := &addresses[i]
		if source != nil && ((source.IP.To4() == nil) != (a.IP.To4() == nil)) {
			continue
		}
		if selected == nil || a.IP.To4() != nil {
			selected = a
		}
		if a.IP.To4() != nil {
			break
		}
	}
	if selected == nil {
		return c, errors.New("目标与源地址的 IP 协议版本不匹配，或没有可用地址")
	}
	c.Address = selected.String()
	c.alternateV6 = ""
	if c.compareFamilies && source == nil && selected.IP.To4() != nil {
		for _, a := range addresses {
			if a.IP.To4() == nil && a.IP.To16() != nil && !a.IP.IsLinkLocalUnicast() {
				c.alternateV6 = a.String()
				break
			}
		}
	}
	c.resolveMS = preciseMS(probeclock.Since(resolveStart))
	if c.Protocol == "icmp" && selected.IP.To4() == nil && (c.DF || c.TOS != 0) {
		return c, errors.New("IPv6 使用 Hop Limit；本版本不对 IPv6 提供 IPv4 的 DF/TOS 选项")
	}
	return c, nil
}

// Probe performs exactly one sample. Synchronous Windows ICMP cancellation is
// observed before and after the native call; timeout bounds its latency to 5s.
func Probe(ctx context.Context, c Config, seq int) Sample {
	c = c.Normalize()
	s := Sample{Seq: seq, Target: c.Target, Address: c.Address, Protocol: c.Protocol, Time: time.Now().Format(time.RFC3339Nano), Status: "error", TTL: c.TTL}
	if ctx.Err() != nil {
		s.Status = "cancelled"
		s.Error = "任务已停止"
		return s
	}
	if err := Validate(c); err != nil {
		s.Error = err.Error()
		return s
	}
	probeStart := probeclock.Now()
	probeCtx, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutMS)*time.Millisecond)
	defer cancel()
	if c.Address == "" || c.Protocol == "http" {
		var err error
		c, err = Resolve(probeCtx, c)
		if err != nil {
			s.Error = err.Error()
			if c.Protocol == "http" {
				s.DNSMs = preciseMS(probeclock.Since(probeStart))
				s.TotalMs = s.DNSMs
				s.RTTMs = s.TotalMs
			}
			if errors.Is(probeCtx.Err(), context.DeadlineExceeded) {
				s.Status = "timeout"
			}
			if ctx.Err() != nil {
				s.Status = "cancelled"
				s.Error = "任务已停止"
			}
			return s
		}
		s.Address = c.Address
	}
	if c.Protocol == "icmp" {
		s = nativeProbe(probeCtx, c, s)
	} else {
		s = applicationProbe(probeCtx, c, s)
	}
	if c.Protocol == "http" {
		s.TotalMs = preciseMS(probeclock.Since(probeStart))
		s.RTTMs = s.TotalMs
	}
	if c.compareFamilies && seq == 1 && c.Source == "" && s.Status == "success" && ctx.Err() == nil {
		s.DualStackHint = familyHint(ctx, c, s, applicationProbe, routeTo)
	}
	if c.ReverseDNS && s.Address != "" && s.Address != "*" && ctx.Err() == nil {
		rctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		if names, e := net.DefaultResolver.LookupAddr(rctx, strings.Split(s.Address, "%")[0]); e == nil && len(names) > 0 {
			s.Hostname = strings.TrimSuffix(names[0], ".")
		}
		cancel()
	}
	if ctx.Err() != nil {
		s.Status = "cancelled"
		s.Error = "任务已停止"
	}
	return s
}

func applicationProbe(ctx context.Context, c Config, s Sample) Sample {
	d := net.Dialer{Timeout: time.Duration(c.TimeoutMS) * time.Millisecond}
	if c.Source != "" {
		a, _ := net.ResolveIPAddr("ip", c.Source)
		if c.Protocol == "udp" {
			d.LocalAddr = &net.UDPAddr{IP: a.IP, Zone: a.Zone}
		} else {
			d.LocalAddr = &net.TCPAddr{IP: a.IP, Zone: a.Zone}
		}
	}
	start := probeclock.Now()
	var err error
	if c.Protocol == "tcp" {
		var conn net.Conn
		conn, err = d.DialContext(ctx, "tcp", net.JoinHostPort(c.Address, strconv.Itoa(c.Port)))
		if conn != nil {
			_ = conn.Close()
		}
	} else if c.Protocol == "udp" {
		var conn net.Conn
		conn, err = d.DialContext(ctx, "udp", net.JoinHostPort(c.Address, strconv.Itoa(c.Port)))
		if err == nil {
			defer conn.Close()
			stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stopClose()
			if deadline, ok := ctx.Deadline(); ok {
				_ = conn.SetDeadline(deadline)
			}
			payload := []byte(c.UDPPayload)
			if len(payload) == 0 {
				payload = []byte("NetPulse")
			}
			_, err = conn.Write(payload)
			if err == nil {
				var n int
				buffer := make([]byte, 65536)
				n, err = conn.Read(buffer)
				if err == nil {
					s.Answers = []string{fmt.Sprintf("收到 %d 字节 UDP 应答", n)}
				}
			}
		}
	} else if c.Protocol == "dns" {
		r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			// The requested resolver is used directly, never the system DNS server.
			var local net.Addr
			if c.Source != "" {
				a, _ := net.ResolveIPAddr("ip", c.Source)
				if strings.HasPrefix(network, "udp") {
					local = &net.UDPAddr{IP: a.IP, Zone: a.Zone}
				} else {
					local = &net.TCPAddr{IP: a.IP, Zone: a.Zone}
				}
			}
			dd := net.Dialer{Timeout: time.Duration(c.TimeoutMS) * time.Millisecond, LocalAddr: local}
			return dd.DialContext(ctx, network, net.JoinHostPort(c.Address, strconv.Itoa(c.Port)))
		}}
		name := c.DNSName
		if c.DNSType != "PTR" && !strings.HasSuffix(name, ".") {
			name += "."
		}
		switch c.DNSType {
		case "A", "AAAA":
			network := "ip4"
			if c.DNSType == "AAAA" {
				network = "ip6"
			}
			var ips []net.IP
			ips, err = r.LookupIP(ctx, network, name)
			for _, a := range ips {
				s.Answers = append(s.Answers, a.String())
			}
		case "TXT":
			s.Answers, err = r.LookupTXT(ctx, name)
		case "MX":
			var mx []*net.MX
			mx, err = r.LookupMX(ctx, name)
			for _, a := range mx {
				s.Answers = append(s.Answers, fmt.Sprintf("%d %s", a.Pref, a.Host))
			}
		case "NS":
			var ns []*net.NS
			ns, err = r.LookupNS(ctx, name)
			for _, a := range ns {
				s.Answers = append(s.Answers, a.Host)
			}
		case "PTR":
			s.Answers, err = r.LookupAddr(ctx, name)
		}
	} else {
		u, _ := url.Parse(c.Target)
		transport := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			_, p, e := net.SplitHostPort(address)
			if e != nil {
				return nil, e
			}
			return d.DialContext(ctx, network, net.JoinHostPort(c.Address, p))
		}, TLSHandshakeTimeout: time.Duration(c.TimeoutMS) * time.Millisecond, ResponseHeaderTimeout: time.Duration(c.TimeoutMS) * time.Millisecond, MaxResponseHeaderBytes: 1 << 20}
		defer transport.CloseIdleConnections()
		client := &http.Client{Transport: transport, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
		var mu sync.Mutex
		var connectStart, tlsStart probeclock.Instant
		var tcpMS, tlsMS, ttfbMS float64
		trace := &httptrace.ClientTrace{ConnectStart: func(_, _ string) { mu.Lock(); connectStart = probeclock.Now(); mu.Unlock() }, ConnectDone: func(_, _ string, _ error) { mu.Lock(); tcpMS = preciseMS(probeclock.Since(connectStart)); mu.Unlock() }, TLSHandshakeStart: func() { mu.Lock(); tlsStart = probeclock.Now(); mu.Unlock() }, TLSHandshakeDone: func(_ tls.ConnectionState, _ error) {
			mu.Lock()
			tlsMS = preciseMS(probeclock.Since(tlsStart))
			mu.Unlock()
		}, GotFirstResponseByte: func() { mu.Lock(); ttfbMS = preciseMS(probeclock.Since(start)); mu.Unlock() }}
		request, e := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, u.String(), nil)
		if e != nil {
			err = e
		} else {
			var response *http.Response
			response, err = client.Do(request)
			if response != nil {
				s.HTTPStatus = response.StatusCode
				if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
					cert := response.TLS.PeerCertificates[0]
					s.CertIssuer = cert.Issuer.String()
					s.CertDays = certRemainingDays(cert)
				}
				if c.Keyword != "" {
					body, readErr := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
					if readErr != nil {
						err = readErr
					} else {
						if len(body) > 1<<20 {
							s.BodyTruncated = true
							body = body[:1<<20]
							s.Error = "为限制内存，仅检查响应前 1 MiB 中的关键字"
						}
						matched := strings.Contains(string(body), c.Keyword)
						s.KeywordMatched = &matched
					}
				}
				_ = response.Body.Close()
			}
		}
		mu.Lock()
		s.TCPMs = tcpMS
		s.TLSMs = tlsMS
		s.TTFBMs = ttfbMS
		mu.Unlock()
		s.DNSMs = c.resolveMS
	}
	s.RTTMs = preciseMS(probeclock.Since(start))
	s.TotalMs = s.RTTMs
	if c.Protocol == "http" {
		if s.TTFBMs > 0 {
			s.TTFBMs = math.Round((s.TTFBMs+s.DNSMs)*100) / 100
		}
	}
	if err == nil {
		s.Status = "success"
		s.Responded = true
		return s
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		s.Code = uint32(errno)
	}
	s.Error = "连接未成功，请检查服务端口、防火墙和网络：" + err.Error()
	s.Status = "unreachable"
	var ne net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()) {
		s.Status = "timeout"
		s.Error = "超时未收到响应，请检查连通性、防火墙和服务状态"
	}
	if errors.Is(err, context.Canceled) {
		s.Status = "cancelled"
		s.Error = "任务已停止"
	}
	var certInvalid x509.CertificateInvalidError
	var certUnknown x509.UnknownAuthorityError
	if errors.As(err, &certInvalid) {
		s.CertIssuer = certInvalid.Cert.Issuer.String()
		s.CertDays = certRemainingDays(certInvalid.Cert)
		s.Error = "TLS 证书验证失败，请检查证书有效期、主机名和信任链：" + err.Error()
	}
	if errors.As(err, &certUnknown) {
		s.CertIssuer = certUnknown.Cert.Issuer.String()
		s.CertDays = certRemainingDays(certUnknown.Cert)
		s.Error = "TLS 证书不受本机信任，请检查服务证书和根证书配置：" + err.Error()
	}
	var dnsError *net.DNSError
	if c.Protocol == "dns" && errors.As(err, &dnsError) && dnsError.IsNotFound {
		s.Status = "dns_error"
		s.Error = "DNS 服务器未找到该名称或指定记录；请检查查询名、记录类型和 DNS 区域"
	}
	if c.Protocol == "udp" && s.Status == "timeout" {
		s.Error = "UDP 未收到应答：可能是端口过滤、服务静默或载荷不匹配，不能据此认定主机离线"
	}
	return s
}

func preciseMS(d time.Duration) float64 { return math.Round(float64(d.Nanoseconds())/1e4) / 100 }
func certRemainingDays(cert *x509.Certificate) int {
	return int(math.Floor(time.Until(cert.NotAfter).Hours() / 24))
}

// Run schedules probes by a monotonic ticker independently of previous timeouts.
// At most MaxInFlight probes are in flight; at capacity ticker events are coalesced rather
// than queued or burst later. Callbacks run serially in completion order, so Seq
// is the stable key for time-aligned charts. Cancellation drains every worker.
// TCP fallback is auxiliary evidence only: the original ICMP sample and its loss
// statistics are preserved, with FallbackPort/Status/RTTMs attached separately.
func Run(ctx context.Context, c Config, onSample func(Sample, Stats)) error {
	c = c.Normalize()
	c.compareFamilies = c.Protocol == "http" || c.Protocol == "dns"
	if err := Validate(c); err != nil {
		return err
	}
	if c.Protocol != "http" {
		var err error
		c, err = Resolve(ctx, c)
		if err != nil {
			return err
		}
	}
	return runResolved(ctx, c, onSample, Probe)
}

func runResolved(ctx context.Context, c Config, onSample func(Sample, Stats), probe func(context.Context, Config, int) Sample) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stats := Stats{}
	results := make(chan Sample, MaxInFlight)
	active, launched, completed := 0, 0, 0
	consecutiveTimeouts := 0
	fallback := false
	launch := func() {
		launched++
		active++
		seq := launched
		useFallback := fallback
		go func() {
			s := probe(runCtx, c, seq)
			if useFallback && s.Status == "timeout" && runCtx.Err() == nil {
				for _, port := range c.FallbackPorts {
					tcp := c
					tcp.Protocol = "tcp"
					tcp.DF = false
					tcp.TOS = 0
					tcp.TTL = 64
					tcp.Size = 32
					tcp.Port = port
					tcp.ReverseDNS = false
					try := probe(runCtx, tcp, seq)
					if try.Status == "success" {
						s.Fallback = true
						s.FallbackPort = port
						s.FallbackStatus = "success"
						s.FallbackRTTMs = try.RTTMs
						s.Error += fmt.Sprintf("；TCP %d 端口可达（%.2f ms），疑似禁 Ping；ICMP 丢包统计保持原值", port, try.RTTMs)
						break
					}
					if runCtx.Err() != nil {
						break
					}
				}
			}
			results <- s
		}()
	}
	launch()
	ticker := time.NewTicker(time.Duration(c.IntervalMS) * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			cancel()
			for active > 0 {
				<-results
				active--
			}
			return ctx.Err()
		case s := <-results:
			active--
			completed++
			if ctx.Err() != nil {
				cancel()
				for active > 0 {
					<-results
					active--
				}
				return ctx.Err()
			}
			if s.Status != "cancelled" {
				if s.Protocol == "icmp" && s.Status == "timeout" {
					consecutiveTimeouts++
				} else if s.Protocol == "icmp" {
					consecutiveTimeouts = 0
				}
				fallback = c.AutoTCPFallback && c.Protocol == "icmp" && consecutiveTimeouts >= c.FallbackAfter
				stats.Update(s)
				if onSample != nil {
					onSample(s, stats)
				}
			}
			if c.Count > 0 && completed == c.Count {
				return nil
			}
		case <-ticker.C:
			if ctx.Err() == nil && active < MaxInFlight && (c.Count == 0 || launched < c.Count) {
				launch()
			}
		}
	}
}
