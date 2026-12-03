// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type TLSIdentity struct {
	CommonName   string   `json:"cn,omitempty"`
	Organization []string `json:"organization,omitempty"`
	DNSNames     []string `json:"dnsNames,omitempty"`
	NotBefore    string   `json:"notBefore"`
	NotAfter     string   `json:"notAfter"`
	Validity     string   `json:"validity"`
}

type SMBIdentity struct {
	Computer string `json:"computer,omitempty"`
	Domain   string `json:"domain,omitempty"`
	DNSHost  string `json:"dnsHost,omitempty"`
	Version  string `json:"version,omitempty"`
}

func certificateIdentity(c *x509.Certificate, now time.Time) TLSIdentity {
	status := "有效期内"
	if now.Before(c.NotBefore) {
		status = "证书尚未生效"
	} else if now.After(c.NotAfter) {
		status = "证书已过期"
	}
	texts := func(values []string) []string {
		out := []string{}
		for _, v := range values[:min(16, len(values))] {
			if v = deviceText(v); v != "" {
				out = append(out, v)
			}
		}
		return out
	}
	return TLSIdentity{deviceText(c.Subject.CommonName), texts(c.Subject.Organization), texts(c.DNSNames),
		c.NotBefore.UTC().Format(time.RFC3339), c.NotAfter.UTC().Format(time.RFC3339), status}
}

func deviceText(value string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(value) {
		if r >= 32 && r != 127 {
			if b.Len() >= 160 {
				break
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}

func deviceDialer(source string) net.Dialer {
	return net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}}
}

func readCertificate(ctx context.Context, ip, source string, port int) *TLSIdentity {
	dial := tls.Dialer{NetDialer: &net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}},
		Config: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS10}} // Certificate metadata only, with no application request.
	conn, err := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return nil
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return nil
	}
	value := certificateIdentity(certs[0], time.Now())
	return &value
}

func readFavicon(ctx context.Context, ip, source string, port int) []byte {
	dial := deviceDialer(source)
	transport := &http.Transport{Proxy: nil, DialContext: dial.DialContext,
		DisableKeepAlives: true, MaxResponseHeaderBytes: 8192}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	scheme := "http"
	if port == 443 {
		scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, "GET", scheme+"://"+net.JoinHostPort(ip, strconv.Itoa(port))+"/favicon.ico", nil)
	if err != nil {
		return nil
	}
	response, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	const limit = 64 << 10
	body, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil
	}
	return body
}

func baseline(d *Device) {
	if slices.Contains(d.Open, 23) {
		d.Badges = appendUnique(d.Badges, "明文 Telnet 开放")
	}
	if strings.EqualFold(strings.TrimSpace(d.Activation), "false") || strings.TrimSpace(d.Activation) == "0" {
		d.Badges = appendUnique(d.Badges, "未激活设备")
	}
}

func applyFingerprint(d *Device, tlsInfo *TLSIdentity, smb *SMBIdentity, icon fingerprintHint) {
	if tlsInfo != nil {
		d.TLS = tlsInfo
		d.Evidence = appendUnique(d.Evidence, "L3-TLS")
		names := append([]string{tlsInfo.CommonName}, tlsInfo.Organization...)
		applyIdentityHint(d, identifyTLS(strings.Join(append(names, tlsInfo.DNSNames...), " ")))
		if tlsInfo.Validity == "证书已过期" {
			d.Badges = appendUnique(d.Badges, tlsInfo.Validity)
		}
	}
	if smb != nil {
		d.SMB = smb
		d.Evidence = appendUnique(d.Evidence, "L3-SMB")
		if d.Name == "" {
			d.Name = smb.Computer
			if d.Name == "" {
				d.Name = smb.DNSHost
			}
		}
		if d.Kind == "" {
			d.Kind = "SMB 文件共享设备"
		}
	}
	if icon.vendor != "" {
		d.Evidence = appendUnique(d.Evidence, "L3-Favicon")
		applyIdentityHint(d, icon)
	}
	baseline(d)
}

func (d Device) Summary() string {
	var fields []string
	if d.TLS != nil {
		fields = append(fields, "证书 "+strings.Join([]string{d.TLS.CommonName, strings.Join(d.TLS.Organization, ", "), strings.Join(d.TLS.DNSNames, ", "), d.TLS.NotAfter, d.TLS.Validity}, " "))
	}
	if d.SMB != nil {
		fields = append(fields, fmt.Sprintf("计算机名 %s 工作组 %s DNS %s 协商版本 %s", d.SMB.Computer, d.SMB.Domain, d.SMB.DNSHost, d.SMB.Version))
	}
	if d.LinkIPv6 != "" {
		fields = append(fields, "IPv6 链路本地 "+d.LinkIPv6)
	}
	return strings.Join(append(append(fields, d.Badges...), d.VLAN), " · ")
}
