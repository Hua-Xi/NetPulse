package speedtest

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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
func httpsDNS(addr string) dnsLookup {
	return func(ctx context.Context, host string) ([]net.IP, error) {
		c := client()
		defer c.CloseIdleConnections()
		req, e := http.NewRequestWithContext(ctx, "GET", addr+"?type=A&name="+url.QueryEscape(host), nil)
		if e != nil {
			return nil, e
		}
		res, e := c.Do(req)
		if e != nil {
			return nil, e
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, fmt.Errorf("HTTP %d", res.StatusCode)
		}
		var data struct {
			Status int
			TC     bool
			Answer []struct {
				Type int
				Data string
			}
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 65537))
		if e != nil || len(b) > 65536 || json.Unmarshal(b, &data) != nil || data.Status != 0 || data.TC {
			return nil, errors.New("域名无响应或返回无效")
		}
		var out []net.IP
		for _, v := range data.Answer {
			if ip := net.ParseIP(v.Data); v.Type == 1 && ip.To4() != nil {
				out = append(out, ip)
			}
		}
		return out, nil
	}
}
func DNS(ctx context.Context, host string) ([]DNSResult, error) {
	return compareDNS(ctx, host, []dnsLookup{resolver(""), resolver("223.5.5.5:53"), resolver("119.29.29.29:53"), httpsDNS("https://dns.google/resolve")})
}

// DNSWithServer adds an operator-selected DNS IP or HTTPS JSON DoH endpoint.
func DNSWithServer(ctx context.Context, host, server string) ([]DNSResult, error) {
	if server == "" {
		return DNS(ctx, host)
	}
	var lookup dnsLookup
	if ip := net.ParseIP(server); ip != nil {
		lookup = resolver(net.JoinHostPort(ip.String(), "53"))
	} else {
		u, e := url.Parse(server)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
			return nil, errors.New("自定义 DNS 地址无效")
		}
		lookup = httpsDNS(server)
	}
	return compareDNS(ctx, host, []dnsLookup{resolver(""), resolver("223.5.5.5:53"), resolver("119.29.29.29:53"), httpsDNS("https://dns.google/resolve"), lookup})
}
func compareDNS(ctx context.Context, host string, lookups []dnsLookup) ([]DNSResult, error) {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if !domainName(host) || net.ParseIP(host) != nil {
		return nil, errors.New("请输入域名，例如 example.com")
	}
	ctx, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	var wg sync.WaitGroup
	r := make([]DNSResult, len(lookups))
	names := []string{"本机 DNS", "阿里 DNS", "腾讯 DNS", "Google DoH", "自选 DNS / DoH"}
	for i, f := range lookups {
		wg.Add(1)
		go func(i int, f dnsLookup) {
			defer wg.Done()
			start := time.Now()
			ips, e := f(ctx, host)
			v := DNSResult{Source: names[i], Ms: rounded(float64(time.Since(start)) / float64(time.Millisecond)), IPs: []string{}}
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
	return r, nil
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

func SSL(ctx context.Context, target string) (Certificate, error) {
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
	d := tls.Dialer{Config: &tls.Config{ServerName: host, InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}}
	c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if e != nil {
		return v, errors.New("TLS 握手失败，请检查协议、端口与网络")
	}
	defer c.Close()
	chain := c.(*tls.Conn).ConnectionState().PeerCertificates
	if len(chain) == 0 {
		return v, errors.New("对端未提供证书")
	}
	return inspectCertificate(host, chain, time.Now(), nil), nil
}
func inspectCertificate(host string, chain []*x509.Certificate, now time.Time, roots *x509.CertPool) Certificate {
	leaf := chain[0]
	pool := x509.NewCertPool()
	for _, v := range chain[1:] {
		pool.AddCert(v)
	}
	_, err := leaf.Verify(x509.VerifyOptions{Intermediates: pool, Roots: roots, CurrentTime: now})
	days := int(math.Floor(leaf.NotAfter.Sub(now).Hours() / 24))
	v := Certificate{Host: host, Issuer: leaf.Issuer.String(), Expires: leaf.NotAfter.UTC().Format(time.RFC3339), Days: days, Matched: leaf.VerifyHostname(host) == nil, Trusted: err == nil, Level: "ok", Note: "证书有效"}
	switch {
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
		v.Note += "；证书与访问地址不匹配"
	}
	if !v.Trusted {
		v.Level = "danger"
		v.Note += "；当前电脑未能验证证书链或有效期"
	}
	return v
}
