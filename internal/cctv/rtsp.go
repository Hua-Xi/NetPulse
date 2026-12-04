package cctv

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"netpulse/internal/cctvprov"
	"netpulse/internal/probeclock"
	"strconv"
	"strings"
	"time"
)

type Track struct {
	Codec   string `json:"codec"`
	Payload int    `json:"payload"`
	Clock   int    `json:"clock"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	control string
	fmtp    string
}

func tracks(body string) []Track {
	var out []Track
	var pts []int
	var media map[int]Track
	var control string
	flush := func() {
		for _, pt := range pts {
			t := media[pt]
			if t.Clock > 0 && (t.Codec == "H264" || t.Codec == "H265") {
				if t.Width <= 0 || t.Height <= 0 {
					t.Width, t.Height = dimensions(t, t.fmtp)
				}
				t.control = control
				out = append(out, t)
				break
			}
		}
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "m=") {
			flush()
			pts = nil
			media = nil
			control = ""
			f := strings.Fields(line)
			if len(f) >= 4 && f[0] == "m=video" {
				media = map[int]Track{}
				for _, s := range f[3:] {
					i, e := strconv.Atoi(s)
					if e == nil && i >= 0 && i <= 127 {
						pts = append(pts, i)
						media[i] = Track{Payload: i}
					}
				}
			}
			continue
		}
		if media == nil {
			continue
		}
		if strings.HasPrefix(line, "a=control:") {
			control = strings.TrimPrefix(line, "a=control:")
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		f := strings.Fields(v)
		if len(f) < 2 {
			continue
		}
		pt, e := strconv.Atoi(f[0])
		t, ok := media[pt]
		if e != nil || !ok {
			continue
		}
		switch k {
		case "a=rtpmap":
			codec, freq, _ := strings.Cut(f[1], "/")
			t.Codec = strings.ToUpper(codec)
			if t.Codec == "HEVC" {
				t.Codec = "H265"
			}
			t.Clock, _ = strconv.Atoi(freq)
		case "a=fmtp":
			t.fmtp = strings.Join(f[1:], " ")
		case "a=framesize":
			fmt.Sscanf(f[1], "%d-%d", &t.Width, &t.Height)
		}
		media[pt] = t
	}
	flush()
	return out
}

type response struct {
	code int
	h    map[string]string
	body []byte
}
type client struct {
	ctx  context.Context
	host string
	net.Conn
	r    *bufio.Reader
	seq  int
	sid  string
	a    auth
	cred credentials
}

var bad = errors.New("RTSP 响应格式无效")

func (c *client) request(method, uri, extra string) (response, error) {
	var out response
	release, err := cctvprov.AcquireLogin(c.ctx, c.host)
	if err != nil {
		return out, err
	}
	defer release()
	for attempt := 0; attempt < 2; attempt++ {
		c.seq++
		header, e := c.a.header(c.cred, method, uri)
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
		if out.code == 403 || cctvprov.LoginHeadersRejected(func(k string) string { return out.h[strings.ToLower(k)] }) || cctvprov.LoginRejected(out.code, []byte(strings.Join(fields[2:], " "))) || cctvprov.LoginRejected(out.code, out.body) || out.code == 401 && (header != "" || attempt != 0 || c.cred.User == "" || out.h["www-authenticate"] == "") {
			return out, fmt.Errorf("RTSP %d：%w", out.code, cctvprov.Trip(c.host))
		}
		if out.code != 401 {
			return out, nil
		}
		c.a.challenge = out.h["www-authenticate"]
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
func udpPair(ip net.IP) (*net.UDPConn, *net.UDPConn, error) {
	for i := 0; i < 64; i++ {
		a, e := net.ListenUDP("udp", &net.UDPAddr{IP: ip})
		if e != nil {
			return nil, nil, e
		}
		p := a.LocalAddr().(*net.UDPAddr).Port
		if p%2 == 0 && p < 65535 {
			b, e := net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: p + 1})
			if e == nil {
				return a, b, nil
			}
		}
		a.Close()
	}
	return nil, nil, errors.New("本机无可用 RTP 端口对")
}
func sample(ctx context.Context, u *url.URL, cred credentials, seconds int, transport string, r *Result) error {
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, e := d.DialContext(ctx, "tcp", address(u))
	if e != nil {
		return errors.New("RTSP 连接失败，请核对地址、路由与监听端口")
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	loginHost, _, err := net.SplitHostPort(conn.RemoteAddr().String())
	if err != nil {
		return bad
	}
	c := client{ctx: ctx, host: loginHost, Conn: conn, r: bufio.NewReaderSize(conn, 8192), cred: cred}
	conn.SetDeadline(time.Now().Add(6 * time.Second))
	uri := u.String()
	if _, e = c.ok("OPTIONS", uri, ""); e != nil {
		return e
	}
	desc, e := c.ok("DESCRIBE", uri, "Accept: application/sdp\r\n")
	if e != nil {
		return e
	}
	r.Tracks = tracks(string(desc.body))
	if len(r.Tracks) == 0 {
		return errors.New("SDP 未声明 H.264/H.265 视频轨道")
	}
	base := *u
	if ref := desc.h["content-base"]; ref != "" {
		v, e := resolve(u, ref)
		if e != nil {
			return e
		}
		base = *v
	} else if !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
		base.RawPath = ""
	}
	track := u
	if ref := r.Tracks[0].control; ref != "" && ref != "*" {
		track, e = resolve(&base, ref)
		if e != nil {
			return e
		}
	}
	var setup response
	var udp *net.UDPConn
	channel, srcPort := 0, 0
	if transport != "udp" {
		setup, e = c.ok("SETUP", track.String(), "Transport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n")
		if e != nil && (transport != "auto" || setup.code != 461) {
			return e
		}
	}
	if transport == "udp" || setup.code == 461 {
		var rtcp *net.UDPConn
		udp, rtcp, e = udpPair(conn.LocalAddr().(*net.TCPAddr).IP)
		if e != nil {
			return errors.New("无法绑定本地 RTP 端口")
		}
		defer udp.Close()
		defer rtcp.Close()
		end := context.AfterFunc(ctx, func() { udp.Close() })
		defer end()
		p := udp.LocalAddr().(*net.UDPAddr).Port
		setup, e = c.ok("SETUP", track.String(), fmt.Sprintf("Transport: RTP/AVP;unicast;client_port=%d-%d\r\n", p, p+1))
		if e != nil {
			return e
		}
		r.Transport = "UDP"
	} else {
		r.Transport = "TCP"
	}
	negotiated := strings.Split(strings.ToLower(setup.h["transport"]), ";")
	if udp == nil && negotiated[0] != "rtp/avp/tcp" || udp != nil && negotiated[0] != "rtp/avp" && negotiated[0] != "rtp/avp/udp" {
		return bad
	}
	for _, s := range negotiated[1:] {
		k, v, _ := strings.Cut(strings.TrimSpace(s), "=")
		one, _, _ := strings.Cut(v, "-")
		if k == "interleaved" || k == "server_port" {
			n, e := strconv.Atoi(one)
			if e != nil || n < 0 || n > 65535 {
				return bad
			}
			if k == "interleaved" {
				if n > 255 {
					return bad
				}
				channel = n
			} else {
				srcPort = n
			}
		}
	}
	c.sid, _, _ = strings.Cut(setup.h["session"], ";")
	if c.sid == "" {
		return bad
	}
	defer func() {
		conn.SetWriteDeadline(time.Now().Add(100 * time.Millisecond))
		release, err := cctvprov.AcquireLogin(ctx, c.host)
		if err != nil {
			return
		}
		defer release()
		h, _ := c.a.header(cred, "TEARDOWN", uri)
		extra := ""
		if h != "" {
			extra = "Authorization: " + h + "\r\n"
		}
		fmt.Fprintf(conn, "TEARDOWN %s RTSP/1.0\r\nCSeq: %d\r\nSession: %s\r\n%s\r\n", uri, c.seq+1, c.sid, extra)
	}()
	if _, e = c.ok("PLAY", uri, ""); e != nil {
		return e
	}
	r.authenticated = c.a.challenge != ""
	stats := newSamples(r.Tracks[0])
	start := time.Now()
	precise := probeclock.Now()
	until := start.Add(time.Duration(seconds) * time.Second)
	conn.SetReadDeadline(until)
	if udp != nil {
		udp.SetReadDeadline(until)
	}
	buf := make([]byte, 65536)
	var head [4]byte
	peer := conn.RemoteAddr().(*net.TCPAddr).IP
	for time.Now().Before(until) {
		var n int
		if udp != nil {
			var from *net.UDPAddr
			n, from, e = udp.ReadFromUDP(buf)
			if e == nil && (!from.IP.Equal(peer) || srcPort != 0 && srcPort != from.Port) {
				continue
			}
		} else {
			_, e = io.ReadFull(c.r, head[:])
			if e == nil {
				if head[0] != '$' {
					return bad
				}
				n = int(binary.BigEndian.Uint16(head[2:]))
				_, e = io.ReadFull(c.r, buf[:n])
				if e == nil && int(head[1]) != channel {
					continue
				}
			}
		}
		if e != nil {
			break
		}
		stats.add(buf[:n], start.Add(probeclock.Since(precise)))
	}
	r.Metrics = stats.finish(probeclock.Since(precise))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		if ne, ok := e.(net.Error); !ok || !ne.Timeout() {
			return errors.New("采样期间视频连接中断")
		}
	}
	if r.Metrics.Packets == 0 {
		return errors.New("PLAY 成功，采样窗口未收到视频 RTP")
	}
	return nil
}
