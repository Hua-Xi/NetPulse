package speedtest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

type DNSResult struct {
	Source string   `json:"source"`
	Ms     float64  `json:"ms"`
	IPs    []string `json:"ips"`
	Note   string   `json:"note"`
}

func domainName(s string) bool {
	if len(s) > 253 || s == "" {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

type dnsLookup func(context.Context, string) ([]net.IP, error)

func resolver(addr string) dnsLookup {
	r := net.DefaultResolver
	if addr != "" {
		r = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		}}
	}
	return func(ctx context.Context, host string) ([]net.IP, error) { return r.LookupIP(ctx, "ip4", host+".") }
}

// Support RFC 8484 wire-format GET and the desktop JSON resolver API.
func (e Engine) httpsDNS(addr string) dnsLookup {
	return func(ctx context.Context, host string) ([]net.IP, error) {
		name, err := dnsmessage.NewName(host + ".")
		if err != nil {
			return nil, err
		}
		m := dnsmessage.Message{Header: dnsmessage.Header{RecursionDesired: true}, Questions: []dnsmessage.Question{{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}}}
		wire, err := m.Pack()
		if err != nil {
			return nil, err
		}
		u, err := url.Parse(addr)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("dns", base64.RawURLEncoding.EncodeToString(wire))
		q.Set("name", host)
		q.Set("type", "A")
		u.RawQuery = q.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/dns-message, application/dns-json;q=0.9, application/json;q=0.8")
		cl := e.client()
		defer cl.CloseIdleConnections()
		res, err := cl.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 65537))
		if err != nil || len(b) > 65536 {
			return nil, errors.New("DoH 响应过长或读取失败")
		}
		kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
		var out []net.IP
		if kind == "application/dns-message" {
			var reply dnsmessage.Message
			if reply.Unpack(b) != nil || !reply.Response || reply.ID != 0 || reply.Truncated || reply.RCode != dnsmessage.RCodeSuccess ||
				len(reply.Questions) != 1 || reply.Questions[0].Type != dnsmessage.TypeA || reply.Questions[0].Class != dnsmessage.ClassINET || !strings.EqualFold(reply.Questions[0].Name.String(), name.String()) {
				return nil, errors.New("DoH 查询应答无效")
			}
			for _, ans := range reply.Answers {
				if a, ok := ans.Body.(*dnsmessage.AResource); ok {
					out = append(out, net.IP(a.A[:]))
				}
			}
		} else {
			var data struct {
				Status *int
				TC     bool
				Answer []struct {
					Type int
					Data string
				}
			}
			if json.Unmarshal(b, &data) != nil || data.Status == nil || *data.Status != 0 || data.TC {
				return nil, errors.New("DoH 查询应答无效")
			}
			for _, v := range data.Answer {
				if a := net.ParseIP(v.Data); v.Type == 1 && a.To4() != nil {
					out = append(out, a)
				}
			}
		}
		return out, nil
	}
}

type DNSConfig struct {
	Host   string `json:"host"`
	Server string `json:"server"`
	DoHURL string `json:"dohUrl"`
}
type namedLookup struct {
	name   string
	lookup dnsLookup
}

func (e Engine) DNS(ctx context.Context, cfg DNSConfig) ([]DNSResult, error) {
	var targets []namedLookup
	if cfg.Server != "" {
		addr := cfg.Server
		if ip, err := netip.ParseAddr(addr); err == nil {
			addr = net.JoinHostPort(ip.String(), "53")
		}
		host, port, err := net.SplitHostPort(addr)
		_, ipErr := netip.ParseAddr(host)
		p, portErr := strconv.ParseUint(port, 10, 16)
		if err != nil || ipErr != nil || portErr != nil || p == 0 {
			return nil, errors.New("请填写 DNS 服务器的 IP 或 IP:端口")
		}
		targets = append(targets, namedLookup{"指定 DNS", resolver(addr)})
	}
	if cfg.DoHURL != "" {
		u, err := url.Parse(cfg.DoHURL)
		if err != nil || !validURL(cfg.DoHURL) || u.Scheme != "https" {
			return nil, errors.New("请填写有效的 HTTPS DoH 地址")
		}
		targets = append(targets, namedLookup{"指定 DoH", e.httpsDNS(cfg.DoHURL)})
	}
	if len(targets) == 0 {
		phone := resolver("")
		if e.Resolve != nil {
			phone = func(ctx context.Context, host string) ([]net.IP, error) {
				addrs, err := e.Resolve(ctx, host)
				var ips []net.IP
				for _, a := range addrs {
					ips = append(ips, a.IP)
				}
				return ips, err
			}
		}
		targets = append(targets, namedLookup{"手机 DNS", phone})
	}
	return compareDNS(ctx, cfg.Host, targets)
}

func compareDNS(ctx context.Context, host string, lookups []namedLookup) ([]DNSResult, error) {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if !domainName(host) || net.ParseIP(host) != nil {
		return nil, errors.New("请输入域名，例如 example.com")
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	var wg sync.WaitGroup
	r := make([]DNSResult, len(lookups))

	for i, f := range lookups {
		wg.Add(1)
		go func(i int, f namedLookup) {
			defer wg.Done()
			start := time.Now()
			ips, e := f.lookup(ctx, host)
			v := DNSResult{Source: f.name, Ms: rounded(float64(time.Since(start)) / float64(time.Millisecond)), IPs: []string{}}
			seen := map[string]bool{}
			for _, ip := range ips {
				if ip.To4() != nil && !seen[ip.String()] {
					v.IPs = append(v.IPs, ip.String())
					seen[ip.String()] = true
				}
			}
			sort.Strings(v.IPs)
			if e != nil {
				v.Note = "查询失败，请核对解析器可达性与域名"
			} else if len(v.IPs) == 0 {
				v.Note = "没有 A 记录"
			}
			r[i] = v
		}(i, f)
	}
	wg.Wait()
	signatures := map[string]bool{}
	for _, v := range r {
		if len(v.IPs) > 0 {
			signatures[strings.Join(v.IPs, ",")] = true
		}
	}
	if len(signatures) > 1 {
		for i := range r {
			if len(r[i].IPs) > 0 {
				r[i].Note = "返回地址有差异，CDN 调度或内外网解析都可能造成差异"
			}
		}
	}
	return r, ctx.Err()
}

type Certificate struct {
	Host    string `json:"host"`
	Issuer  string `json:"issuer"`
	Expires string `json:"expires"`
	Days    int    `json:"days"`
	Matched bool   `json:"matched"`
	Trusted bool   `json:"trusted"`
	Level   string `json:"level"`
	Note    string `json:"note"`
}

func (engine Engine) SSL(ctx context.Context, target string) (Certificate, error) {
	var v Certificate
	t := strings.TrimSpace(target)
	if len(t) > 2048 {
		return v, errors.New("地址过长")
	}
	if ip, e := netip.ParseAddr(t); e == nil && ip.Is6() {
		t = "[" + ip.String() + "]"
	}
	if !strings.Contains(t, "://") {
		t = "https://" + t
	}
	u, e := url.Parse(t)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" {
		return v, errors.New("请输入 HTTPS 地址或主机和端口")
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "443"
	}
	n, e := strconv.Atoi(port)
	if e != nil || n <= 0 || n > 65535 {
		return v, errors.New("端口应为 1–65535")
	}
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	// Diagnostics must inspect expired and mismatched certificates. No application data is sent; verify the returned chain independently.
	raw, e := engine.dial(ctx, "tcp", net.JoinHostPort(host, port))
	if e != nil {
		return v, errors.New("无法连接 TLS 端点")
	}
	defer raw.Close()
	c := tls.Client(raw, &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: tls.VersionTLS12})
	e = c.HandshakeContext(ctx)
	if e != nil {
		return v, errors.New("TLS 握手失败，请检查协议、端口与网络")
	}
	defer c.Close()
	chain := c.ConnectionState().PeerCertificates
	if len(chain) == 0 {
		return v, errors.New("对端未提供证书")
	}
	return inspectCertificate(host, chain, time.Now(), engine.roots), nil
}
func inspectCertificate(host string, chain []*x509.Certificate, now time.Time, roots *x509.CertPool) Certificate {
	leaf := chain[0]
	pool := x509.NewCertPool()
	for _, v := range chain[1:] {
		pool.AddCert(v)
	}
	_, err := leaf.Verify(x509.VerifyOptions{Intermediates: pool, Roots: roots, CurrentTime: now})
	days := int(math.Floor(leaf.NotAfter.Sub(now).Hours() / 24))
	v := Certificate{Host: host, Issuer: leaf.Issuer.String(), Expires: leaf.NotAfter.UTC().Format(time.RFC3339), Days: days, Matched: leaf.VerifyHostname(host) == nil, Trusted: err == nil, Level: "ok"}
	switch {
	case now.Before(leaf.NotBefore):
		v.Level = "danger"
		v.Note = "证书尚未生效"
	case !now.Before(leaf.NotAfter):
		v.Level = "danger"
		v.Note = "证书已到期"
	case days < 7:
		v.Level = "danger"
		v.Note = "证书将在 7 天内到期"
	case days < 30:
		v.Level = "warning"
		v.Note = "证书将在 30 天内到期"
	}
	if !v.Matched {
		v.Level = "danger"
		v.Note = strings.TrimPrefix(v.Note+"；证书与访问地址不匹配", "；")
	}
	if !v.Trusted {
		v.Level = "danger"
		v.Note = strings.TrimPrefix(v.Note+"；手机未能验证证书链或有效期", "；")
	}
	if v.Note == "" {
		v.Note = "证书有效"
	}
	return v
}
