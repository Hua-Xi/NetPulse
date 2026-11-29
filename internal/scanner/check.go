package scanner

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"netpulse/internal/ping"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type ConnectEngine struct{}

var titlePattern = regexp.MustCompile(`(?is)<title(?:\s[^>]*)?>([^<]{1,512})</title\s*>`)

func hostOf(a string) string {
	h, _, e := net.SplitHostPort(a)
	if e == nil {
		return h
	}
	return a
}
func (e ConnectEngine) Check(ctx context.Context, c Endpoint) (Report, error) {
	return e.checkAddress(ctx, c, "")
}

func (e ConnectEngine) checkAddress(ctx context.Context, c Endpoint, pinned string) (Report, error) {
	started := time.Now()
	c, err := c.Normalize()
	if err != nil {
		return Report{}, err
	}
	r, err := newReport("手动服务核验")
	if err != nil {
		return r, err
	}
	deadline, cancel := context.WithTimeout(ctx, time.Duration(c.TimeoutMS)*time.Millisecond)
	defer cancel()
	h := Host{Address: c.Target, Name: c.Target, State: "unknown"}
	s := Service{Port: c.Port, Protocol: "tcp", State: "unknown", Name: c.Protocol}
	if c.Protocol == "dns" {
		cfg := (ping.Config{Target: c.Target, Port: c.Port, Protocol: "dns", DNSName: "example.com", TimeoutMS: c.TimeoutMS, Count: 1}).Normalize()
		cfg, err = ping.Resolve(deadline, cfg)
		if err != nil {
			return r, err
		}
		h.Address = cfg.Address
		s.Protocol = "udp"
		sample := ping.Probe(deadline, cfg, 1)
		if sample.Status == "success" {
			s.State = "open"
			s.Reason = "DNS 查询收到预期答复"
			h.State = "up"
		} else {
			s.State = "open|filtered"
			s.Reason = "未收到预期 DNS 答复，服务状态待复核"
		}
	} else {
		address := c.Target
		if pinned != "" {
			address = pinned
		}
		addr, err := netip.ParseAddr(address)
		if err != nil {
			ips, lookupErr := net.DefaultResolver.LookupNetIP(deadline, "ip", c.Target)
			if lookupErr != nil || len(ips) == 0 {
				if ctx.Err() != nil {
					return r, ctx.Err()
				}
				return r, errors.New("目标名称未解析到有效 IP")
			}
			addr = ips[0].Unmap()
		}
		h.Address = addr.String()
		if addr.IsUnspecified() || addr.IsMulticast() {
			return r, errors.New("目标地址须为单播地址")
		}
		ep := net.JoinHostPort(h.Address, strconv.Itoa(c.Port))
		cn, e := new(net.Dialer).DialContext(deadline, "tcp", ep)
		if e != nil {
			switch {
			case errors.Is(e, syscall.ECONNREFUSED) || errors.Is(e, syscall.Errno(10061)):
				s.State = "closed"
				s.Reason = "对端明确拒绝连接"
				h.State = "up"
			case errors.Is(e, context.DeadlineExceeded) || errors.Is(e, syscall.ETIMEDOUT) || errors.Is(e, syscall.Errno(10060)):
				s.State = "filtered"
				s.Reason = "超时，可能被过滤或链路丢包"
			default:
				s.Reason = "地址解析或路由失败，无法判断端口状态"
			}
		} else {
			defer cn.Close()
			h.Address = hostOf(cn.RemoteAddr().String())
			h.State = "up"
			s.State = "open"
			s.Reason = "已完成 TCP 握手"
			socket := cn
			finished := make(chan struct{})
			stop := context.AfterFunc(deadline, func() { defer close(finished); socket.SetDeadline(time.Now()) })
			defer func() {
				if !stop() {
					<-finished
				}
			}()
			end, _ := deadline.Deadline()
			cn.SetDeadline(end)
			if c.Protocol == "https" {
				tlsConn := tls.Client(cn, &tls.Config{ServerName: c.Target, MinVersion: tls.VersionTLS12})
				if e = tlsConn.HandshakeContext(deadline); e == nil {
					cn = tlsConn
					cert := tlsConn.ConnectionState().PeerCertificates[0]
					s.Issuer = cert.Issuer.String()
					days := int(time.Until(cert.NotAfter).Hours() / 24)
					s.CertDays = &days
				} else {
					var certErr *tls.CertificateVerificationError
					if errors.As(e, &certErr) && len(certErr.UnverifiedCertificates) > 0 {
						cert := certErr.UnverifiedCertificates[0]
						s.Issuer = cert.Issuer.String()
						days := int(time.Until(cert.NotAfter).Hours() / 24)
						s.CertDays = &days
					}
					s.Reason += "；TLS 验证未通过"
				}
			}
			if (c.Protocol == "http" || c.Protocol == "https") && e == nil {
				u := url.URL{Scheme: c.Protocol, Host: net.JoinHostPort(c.Target, strconv.Itoa(c.Port)), Path: "/"}
				req, err := http.NewRequestWithContext(deadline, http.MethodGet, u.String(), nil)
				if err != nil {
					return r, errors.New("服务地址无法用于 HTTP 请求")
				}
				if err := req.Write(cn); err == nil {
					resp, re := http.ReadResponse(bufio.NewReader(io.LimitReader(cn, 64<<10)), req)
					if re == nil {
						b, _ := io.ReadAll(io.LimitReader(resp.Body, 32768))
						resp.Body.Close()
						s.Product = clean(resp.Header.Get("Server"))
						s.Reason += "；HTTP " + strconv.Itoa(resp.StatusCode)
						if m := titlePattern.FindSubmatch(b); m != nil {
							s.Title = clean(html.UnescapeString(string(m[1])))
						}
					}
				}
			} else if c.Protocol == "tcp" {
				cn.SetReadDeadline(minTime(end, time.Now().Add(180*time.Millisecond)))
				var banner [256]byte
				n, _ := cn.Read(banner[:])
				if n > 0 {
					s.Product = clean(string(banner[:n]))
				}
			}
		}
	}
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	if a, e := netip.ParseAddr(h.Address); e == nil {
		h.Address = a.Unmap().String()
	}
	h.Services = []Service{s}
	enrich(&h)
	r.ElapsedSeconds = time.Since(started).Seconds()
	r.Hosts = append(r.Hosts, h)
	return r, nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
func clean(s string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "")))
	if len(r) > 512 {
		r = r[:512]
	}
	return strings.TrimSpace(string(r))
}
