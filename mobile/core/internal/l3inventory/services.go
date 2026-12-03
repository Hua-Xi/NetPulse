package l3inventory

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The announced service is kept as evidence only. Do not follow an address on another host.
func serviceURLs(raw []byte, ip netip.Addr) []string {
	var x struct {
		Matches []struct {
			Addresses string `xml:"XAddrs"`
		} `xml:"Body>ProbeMatches>ProbeMatch"`
	}
	if len(raw) > 32768 || xml.Unmarshal(raw, &x) != nil {
		return nil
	}
	var list []string
	for _, m := range x.Matches {
		for _, s := range strings.Fields(m.Addresses) {
			u, e := url.Parse(s)
			if e != nil || len(s) > 512 || u.User != nil || u.Hostname() != ip.String() || (u.Scheme != "http" && u.Scheme != "https") {
				continue
			}
			u.RawQuery = ""
			u.Fragment = ""
			if len(list) < 8 {
				list = append(list, u.String())
			}
		}
	}
	return list
}
func serviceHeader(ctx context.Context, ip netip.Addr, source string, port int) string {
	dial := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}}
	c, e := dial.DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if e != nil {
		return ""
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	var rw net.Conn = c
	if port == 443 {
		// Use normal certificate verification; a self-signed appliance can still be identified by other evidence.
		secured := tls.Client(c, &tls.Config{ServerName: ip.String(), MinVersion: tls.VersionTLS12})
		if secured.HandshakeContext(ctx) != nil {
			return ""
		}
		rw = secured
	}
	protocol := "HTTP/"
	request := "HEAD / HTTP/1.1\r\nHost: " + ip.String() + "\r\nConnection: close\r\n\r\n"
	if port == 554 {
		protocol = "RTSP/"
		request = "OPTIONS * RTSP/1.0\r\nCSeq: 1\r\n\r\n"
	}
	if _, e = io.WriteString(rw, request); e != nil {
		return ""
	}
	reader := textproto.NewReader(bufio.NewReader(io.LimitReader(rw, 8192)))
	first, e := reader.ReadLine()
	if e != nil || !strings.HasPrefix(first, protocol) {
		return ""
	}
	h, e := reader.ReadMIMEHeader()
	if e != nil {
		return ""
	}
	server := strings.TrimSpace(h.Get("Server"))
	// Authentication challenges sometimes contain nonces. Keep only the advertised realm.
	realm := ""
	auth := h.Get("WWW-Authenticate")
	if i := strings.Index(strings.ToLower(auth), "realm=\""); i >= 0 {
		if v, _, ok := strings.Cut(auth[i+7:], "\""); ok {
			realm = v
		}
	}
	desc := strings.TrimSpace(server + " " + realm)
	if len(desc) > 180 {
		desc = desc[:180]
	}
	if strings.ContainsAny(desc, "\x00\r\n") {
		return ""
	}
	if desc == "" {
		if port == 554 {
			return "RTSP"
		}
		return ""
	}
	return fmt.Sprintf("%s %s", strings.TrimRight(protocol, "/"), desc)
}
func applyHint(d *Device, text string) {
	t := strings.ToLower(text)
	if d.Vendor == "" || d.Vendor == "未知" {
		for _, v := range []struct{ key, name string }{{"hikvision", "海康威视"}, {"dahua", "大华"}, {"uniview", "宇视"}} {
			if strings.Contains(t, v.key) {
				d.Vendor = v.name
				break
			}
		}
	}
	if d.Kind != "" {
		return
	}
	switch {
	case strings.HasPrefix(text, "RTSP"):
		d.Kind = "视频设备"
	case strings.Contains(t, "jetdirect") || strings.Contains(t, "printer"):
		d.Kind = "打印机"
	case strings.Contains(t, "microsoft-iis"):
		d.Kind = "Windows 主机"
	case strings.Contains(t, "ubuntu") || strings.Contains(t, "linux"):
		d.Kind = "Linux 主机"
	case strings.Contains(t, "switch") || strings.Contains(t, "comware"):
		d.Kind = "交换设备"
	}
}
func serviceInfo(parent context.Context, d *Device, source string) {
	ctx, cancel := context.WithTimeout(parent, 600*time.Millisecond)
	defer cancel()
	for _, port := range d.Open {
		if port == 80 || port == 443 || port == 554 {
			if header := serviceHeader(ctx, netip.MustParseAddr(d.IP), source, port); header != "" {
				d.Services = append(d.Services, header)
				applyHint(d, header)
			}
		}
	}
}
