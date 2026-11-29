package cctvwall

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"netpulse/internal/cctvprov"
	"strconv"
	"strings"
)

type response struct {
	code int
	h    map[string]string
	body []byte
}
type client struct {
	net.Conn
	ctx  context.Context
	r    *bufio.Reader
	seq  int
	sid  string
	a    cctvprov.Auth
	cred cctvprov.Credentials
}

var bad = errors.New("RTSP 响应格式无效")

func (c *client) request(method, uri, extra string) (response, error) {
	var out response
	host, _, e := net.SplitHostPort(c.RemoteAddr().String())
	if e != nil {
		host = c.RemoteAddr().String()
	}
	ctx := c.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	release, e := cctvprov.AcquireLogin(ctx, host)
	if e != nil {
		return out, e
	}
	defer release()
	for attempt := 0; attempt < 2; attempt++ {
		c.seq++
		header, e := c.a.Header(c.cred, method, uri)
		if e != nil {
			return out, e
		}
		var msg strings.Builder
		fmt.Fprintf(&msg, "%s %s RTSP/1.0\r\nCSeq: %d\r\n", method, uri, c.seq)
		if header != "" {
			fmt.Fprintf(&msg, "Authorization: %s\r\n", header)
		}
		if c.sid != "" {
			fmt.Fprintf(&msg, "Session: %s\r\n", c.sid)
		}
		msg.WriteString(extra + "\r\n")
		if _, e = io.WriteString(c.Conn, msg.String()); e != nil {
			return out, errors.New("RTSP 控制连接写入失败")
		}
		line, e := c.r.ReadSlice('\n')
		if e != nil {
			return out, errors.New("摄像头未返回完整 RTSP 响应")
		}
		fields := strings.Fields(string(line))
		if len(fields) < 2 || fields[0] != "RTSP/1.0" {
			return out, bad
		}
		out.code, e = strconv.Atoi(fields[1])
		if e != nil {
			return out, bad
		}
		out.h = map[string]string{}
		for total := 0; ; {
			b, e := c.r.ReadSlice('\n')
			total += len(b)
			if e != nil || total > 32768 {
				return out, bad
			}
			s := strings.TrimSpace(string(b))
			if s == "" {
				break
			}
			k, v, ok := strings.Cut(s, ":")
			if !ok {
				return out, bad
			}
			k = strings.ToLower(k)
			v = strings.TrimSpace(v)
			if strings.ContainsAny(v, "\r\n\x00") {
				return out, bad
			}
			if k == "www-authenticate" && strings.HasPrefix(strings.ToLower(out.h[k]), "digest ") {
				continue
			}
			out.h[k] = v
		}
		if cctvprov.LoginHeadersRejected(func(k string) string { return out.h[strings.ToLower(k)] }) {
			return out, cctvprov.Trip(host)
		}
		if out.h["cseq"] != strconv.Itoa(c.seq) {
			return out, bad
		}
		n := 0
		if s, ok := out.h["content-length"]; ok {
			n, e = strconv.Atoi(s)
			if e != nil || n < 0 || n > 262144 {
				return out, bad
			}
		}
		out.body = make([]byte, n)
		if _, e = io.ReadFull(c.r, out.body); e != nil {
			return out, bad
		}
		if cctvprov.LoginRejected(out.code, out.body) || (out.code == 401 && (header != "" || attempt != 0 || c.cred.User == "" || out.h["www-authenticate"] == "")) {
			return out, cctvprov.Trip(host)
		}
		if out.code != 401 || attempt == 1 || c.cred.User == "" {
			return out, nil
		}
		c.a.Challenge = out.h["www-authenticate"]
	}
	return out, bad
}
func (c *client) ok(method, uri, extra string) (response, error) {
	r, e := c.request(method, uri, extra)
	if e == nil && r.code/100 != 2 {
		e = fmt.Errorf("%s 返回 RTSP %d", method, r.code)
	}
	return r, e
}
func address(u *url.URL) string {
	p := u.Port()
	if p == "" {
		p = "554"
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), p)
}
func resolve(base *url.URL, ref string) (*url.URL, error) {
	if strings.ContainsAny(ref, "\r\n\x00 ") {
		return nil, bad
	}
	u, e := base.Parse(ref)
	if e != nil || u.Scheme != "rtsp" || address(u) != address(base) || u.User != nil {
		return nil, errors.New("摄像头返回了非同源轨道地址")
	}
	return u, nil
}
