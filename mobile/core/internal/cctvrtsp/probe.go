// Package cctvrtsp measures a single operator-selected RTSP video stream.
// It only negotiates TCP interleaving and does not decode or store camera images.
package cctvrtsp

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"netpulse.mobile/internal/cctvguard"
)

type Request struct {
	URL             string `json:"url"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	Seconds         int    `json:"seconds"`
	IncludeEvidence bool   `json:"includeEvidence,omitempty"`
}

type Report struct {
	Kbps          float64 `json:"kbps,omitempty"`
	SourceIP      string  `json:"sourceIP,omitempty"`
	FPS           float64 `json:"fps"`
	Lost          int     `json:"lost"`
	LossPercent   float64 `json:"lossPercent"`
	Packets       int     `json:"packets"`
	Frames        int     `json:"frames"`
	SampleSeconds float64 `json:"sampleSeconds"`
	Transport     string  `json:"transport"`
	Codec         string  `json:"codec"`
}

func Handle(r *http.Request, path string) (any, error) {
	switch path {
	case "rtsp-tips":
		if r.Method != http.MethodGet {
			return nil, errors.New("请使用 GET 获取 RTSP 提示")
		}
		return tips, nil
	case "rtsp":
		if r.Method != http.MethodPost {
			return nil, errors.New("请使用 POST 提交 RTSP 取样")
		}
		var in Request
		d := json.NewDecoder(io.LimitReader(r.Body, 16385))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			return nil, errors.New("RTSP 参数无效")
		}
		report, err := Probe(r.Context(), in)
		if in.IncludeEvidence && err != nil && report.SourceIP != "" {
			return struct {
				Report
				SampleError string `json:"sampleError"`
			}{report, err.Error()}, nil
		}
		return report, err
	}
	return nil, nil
}

func Probe(ctx context.Context, in Request) (Report, error) { return probe(ctx, in, false) }

type protocol struct {
	conn net.Conn
	br   *bufio.Reader
	seq  int
	auth auth
}

type response struct {
	code   int
	locked bool
	h      http.Header
	body   []byte
}

var errWire = errors.New("设备未返回有效的 RTSP 响应")

func (p *protocol) write(method, uri string, h http.Header) error {
	p.seq++
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s RTSP/1.0\r\nCSeq: %d\r\nUser-Agent: NetPulse-Mobile\r\n", method, uri, p.seq)
	if v := p.auth.authorization(method, uri); v != "" {
		fmt.Fprintf(&b, "Authorization: %s\r\n", v)
	}
	for k, values := range h {
		for _, v := range values {
			fmt.Fprintf(&b, "%s: %s\r\n", k, v)
		}
	}
	b.WriteString("\r\n")
	_, err := io.WriteString(p.conn, b.String())
	return err
}

func (p *protocol) send(method, uri string, h http.Header) (response, error) {
	var r response
	p.conn.SetDeadline(time.Now().Add(3 * time.Second))
	if e := p.write(method, uri, h); e != nil {
		return r, errWire
	}
	line, e := p.br.ReadSlice('\n')
	if e != nil {
		return r, errWire
	}
	start := strings.Fields(string(line))
	if len(start) < 2 || start[0] != "RTSP/1.0" {
		return r, errWire
	}
	r.locked = strings.Contains(strings.ToLower(strings.Join(start[2:], " ")), "locked")
	r.code, e = strconv.Atoi(start[1])
	if e != nil {
		return r, errWire
	}
	r.h = http.Header{}
	for total := 0; ; {
		line, e = p.br.ReadSlice('\n')
		total += len(line)
		if e != nil || total > 32768 {
			return r, errWire
		}
		t := strings.TrimRight(string(line), "\r\n")
		if t == "" {
			break
		}
		k, v, ok := strings.Cut(t, ":")
		if !ok || !headerSafe(k) {
			return r, errWire
		}
		r.h.Add(k, strings.TrimSpace(v))
	}
	if r.h.Get("CSeq") != strconv.Itoa(p.seq) {
		return r, errWire
	}
	if l := r.h.Get("Content-Length"); l != "" {
		n, e := strconv.Atoi(l)
		if e != nil || n < 0 || n > 65536 {
			return r, errWire
		}
		r.body = make([]byte, n)
		if _, e = io.ReadFull(p.br, r.body); e != nil {
			return r, errWire
		}
	}
	if r.code >= 400 && strings.Contains(strings.ToLower(string(r.body)), "locked") {
		r.locked = true
	}
	return r, nil
}

type track struct {
	control, codec string
	pt             int
}

func video(sdp string) (track, error) {
	var t track
	active := false
	for _, raw := range strings.Split(sdp, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "m=") {
			if active && t.control != "" {
				break
			}
			f := strings.Fields(line)
			active = false
			if len(f) >= 4 && f[0] == "m=video" {
				n, e := strconv.Atoi(f[3])
				if e == nil && n >= 0 && n <= 127 {
					active = true
					t = track{pt: n, codec: "视频"}
					if n == 26 {
						t.codec = "JPEG"
					}
				}
			}
		}
		if !active {
			continue
		}
		if strings.HasPrefix(line, "a=control:") {
			t.control = strings.TrimPrefix(line, "a=control:")
		}
		prefix := fmt.Sprintf("a=rtpmap:%d ", t.pt)
		if strings.HasPrefix(line, prefix) {
			codec, _, _ := strings.Cut(strings.TrimPrefix(line, prefix), "/")
			if len(codec) <= 32 && headerSafe(codec) {
				t.codec = codec
			}
		}
	}
	if t.control == "" {
		return t, errors.New("未找到可取样的视频轨道")
	}
	return t, nil
}
func addr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = "554"
	}
	return net.JoinHostPort(u.Hostname(), port)
}
func target(raw string, allowLoopback bool) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 2048 || !headerSafe(raw) || u.Scheme != "rtsp" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("请输入不含账号密码的 RTSP 地址")
	}
	ip, e := netip.ParseAddr(u.Hostname())
	if e != nil || !(ip.IsPrivate() || ip.IsLinkLocalUnicast() || allowLoopback && ip.IsLoopback()) {
		return nil, errors.New("请输入设备的局域网 IP 地址")
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return nil, errors.New("端口无效")
		}
	}
	return u, nil
}

func resolveTrack(u *url.URL, base, control string) (string, error) {
	root := *u
	if base != "" {
		b, e := url.Parse(base)
		if e != nil {
			return "", errWire
		}
		root = *u.ResolveReference(b)
	} else if !strings.HasSuffix(root.Path, "/") {
		root.Path += "/"
		root.RawPath = ""
	}
	c, e := url.Parse(control)
	if e != nil {
		return "", errWire
	}
	dest := root.ResolveReference(c)
	if dest.Scheme != "rtsp" || addr(dest) != addr(u) || dest.User != nil || dest.Fragment != "" || !headerSafe(dest.String()) {
		return "", errors.New("设备返回了不属于当前取样地址的轨道")
	}
	return dest.String(), nil
}

func interleaved(s string) (byte, error) {
	fields := strings.Split(s, ";")
	if !strings.EqualFold(strings.TrimSpace(fields[0]), "RTP/AVP/TCP") {
		return 0, errors.New("设备不支持 RTP 通过 TCP 传输")
	}
	for _, f := range fields[1:] {
		k, v, ok := strings.Cut(strings.TrimSpace(f), "=")
		if ok && strings.EqualFold(k, "interleaved") {
			lo, _, _ := strings.Cut(v, "-")
			n, e := strconv.ParseUint(lo, 10, 8)
			if e == nil {
				return byte(n), nil
			}
		}
	}
	return 0, errWire
}
func probe(ctx context.Context, in Request, allowLoopback bool) (result Report, problem error) {
	return probeOnLink(ctx, in, allowLoopback, nil, nil)
}

var ErrNotReady = errors.New("RTSP 连接失败，请检查地址与端口")
var ErrNoFrame = errors.New("尚未收到完整视频帧")

// FirstFrame uses the same authenticated video track as Probe, on a selected local IPv4.
func FirstFrame(ctx context.Context, in Request, local netip.Addr) (time.Time, error) {
	if !local.Is4() || in.Username == "" || in.Password == "" {
		return time.Time{}, errors.New("请核对网卡与已授权的视频凭据")
	}
	var at time.Time
	_, err := probeOnLink(ctx, in, false, &net.TCPAddr{IP: local.AsSlice()}, &at)
	return at, err
}

func probeOnLink(ctx context.Context, in Request, allowLoopback bool, local net.Addr, first *time.Time) (result Report, problem error) {
	u, e := target(in.URL, allowLoopback)
	if e != nil {
		return Report{}, e
	}
	if in.Seconds == 0 {
		in.Seconds = 3
	}
	if in.Seconds < 1 || in.Seconds > 10 || !headerSafe(in.Username) || !headerSafe(in.Password) {
		return Report{}, errors.New("取样时间为 1 至 10 秒，凭据不能包含控制字符")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(in.Seconds)*time.Second+15*time.Second)
	defer cancel()
	host := u.Hostname()
	release, e := cctvguard.Acquire(ctx, host)
	if e != nil {
		return Report{}, e
	}
	defer release()
	conn, e := (&net.Dialer{Timeout: 3 * time.Second, LocalAddr: local}).DialContext(ctx, "tcp", addr(u))
	if e != nil {
		return Report{}, ErrNotReady
	}
	defer conn.Close()
	if in.IncludeEvidence {
		if local, ok := conn.LocalAddr().(*net.TCPAddr); ok {
			defer func() { result.SourceIP = local.IP.String() }()
		}
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	p := protocol{conn: conn, br: bufio.NewReaderSize(conn, 8192), auth: auth{user: in.Username, pass: in.Password}}
	check := func(r response) error {
		if r.locked || r.code == 401 || r.code == 423 || r.code == 403 {
			cctvguard.Trip(host)
			return errAuth
		}
		if r.code != 200 {
			return fmt.Errorf("RTSP 请求未完成（%d）", r.code)
		}
		return nil
	}
	request := func(method, uri string, headers http.Header) (response, error) {
		r, e := p.send(method, uri, headers)
		if e != nil {
			return response{}, e
		}
		// An anonymous challenge starts negotiation. The first rejected credential stops the device.
		if r.code == 401 && !r.locked && p.auth.scheme == "" && in.Username != "" {
			var chosen string
			for _, c := range r.h.Values("WWW-Authenticate") {
				if strings.HasPrefix(strings.ToLower(c), "digest ") {
					chosen = c
					break
				}
				if strings.HasPrefix(strings.ToLower(c), "basic ") {
					chosen = c
				}
			}
			if chosen != "" {
				if e = p.auth.challenge(chosen); e != nil {
					return response{}, e
				}
				r, e = p.send(method, uri, headers)
				if e != nil {
					return response{}, e
				}
			}
		}
		if e = check(r); e != nil {
			return response{}, e
		}
		return r, nil
	}
	r, e := request("DESCRIBE", u.String(), http.Header{"Accept": {"application/sdp"}})
	if e != nil {
		return Report{}, e
	}
	t, e := video(string(r.body))
	if e != nil {
		return Report{}, e
	}
	detector := videoFrame{codec: strings.ToUpper(t.codec)}
	if first != nil && !detector.supported() {
		return Report{}, errors.New("该视频编码暂不能确认完整帧：" + t.codec)
	}
	uri, e := resolveTrack(u, r.h.Get("Content-Base"), t.control)
	if e != nil {
		return Report{}, e
	}
	r, e = request("SETUP", uri, http.Header{"Transport": {"RTP/AVP/TCP;unicast;interleaved=0-1"}})
	if e != nil {
		return Report{}, e
	}
	session, _, _ := strings.Cut(r.h.Get("Session"), ";")
	if session == "" || !headerSafe(session) {
		return Report{}, errWire
	}
	defer func() {
		if !cctvguard.Blocked(host) && ctx.Err() == nil {
			conn.SetWriteDeadline(time.Now().Add(150 * time.Millisecond))
			_ = p.write("TEARDOWN", u.String(), http.Header{"Session": {session}})
		}
	}()
	channel, e := interleaved(r.h.Get("Transport"))
	if e != nil {
		return Report{}, e
	}
	r, e = request("PLAY", u.String(), http.Header{"Session": {session}})
	if e != nil {
		return Report{}, e
	}
	s := sample{received: map[int]bool{}, frames: map[uint32]bool{}}
	start := time.Now()
	conn.SetReadDeadline(start.Add(time.Duration(in.Seconds) * time.Second))
	var frame [4]byte
	data := make([]byte, 65535)
	for {
		_, e = io.ReadFull(p.br, frame[:])
		if e != nil {
			if ctx.Err() != nil {
				return Report{}, errors.New("取样已取消")
			}
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				break
			}
			if errors.Is(e, io.EOF) {
				return Report{}, errors.New("视频流提前结束，请重新取样")
			}
			return Report{}, errWire
		}
		if frame[0] != '$' {
			return Report{}, errWire
		}
		n := int(binary.BigEndian.Uint16(frame[2:]))
		_, e = io.ReadFull(p.br, data[:n])
		if e != nil {
			if ne, ok := e.(net.Error); ok && ne.Timeout() {
				break
			}
			return Report{}, errWire
		}
		if frame[1] == channel {
			if first != nil {
				if detector.add(data[:n], t.pt) {
					*first = time.Now()
					break
				}
				continue
			}
			if e = s.add(data[:n], t.pt); e != nil {
				return Report{}, e
			}
		}
	}
	elapsed := time.Since(start).Seconds()
	if first == nil && len(s.received) == 0 && !in.IncludeEvidence {
		return Report{}, errors.New("取样期间没有收到视频 RTP 数据")
	}
	if first != nil {
		if first.IsZero() {
			return Report{}, ErrNoFrame
		}
		return Report{}, nil
	}
	var report Report
	if len(s.received) == 0 {
		report = Report{Codec: t.codec, Transport: "RTP/TCP", SampleSeconds: elapsed}
	} else {
		report = s.report(t.codec, elapsed)
	}
	return report, nil
}

type sample struct {
	bytes    int64
	received map[int]bool
	frames   map[uint32]bool
	lo, hi   int
	ssrc     uint32
}

func videoPayload(p []byte, pt int) []byte {
	if len(p) < 12 || p[0]>>6 != 2 || int(p[1]&127) != pt {
		return nil
	}
	h := 12 + 4*int(p[0]&15)
	if h > len(p) {
		return nil
	}
	if p[0]&16 != 0 {
		if h+4 > len(p) {
			return nil
		}
		h += 4 + 4*int(binary.BigEndian.Uint16(p[h+2:h+4]))
	}
	end := len(p)
	if p[0]&32 != 0 {
		pad := int(p[len(p)-1])
		if pad == 0 {
			return nil
		}
		end -= pad
	}
	if h >= end {
		return nil
	}
	return p[h:end]
}
func (s *sample) add(p []byte, pt int) error {
	if len(videoPayload(p, pt)) == 0 {
		return nil
	}
	seq := int(binary.BigEndian.Uint16(p[2:4]))
	ssrc := binary.BigEndian.Uint32(p[8:12])
	if len(s.received) == 0 {
		s.lo, s.hi, s.ssrc = seq, seq, ssrc
	} else {
		if ssrc != s.ssrc {
			return errors.New("视频源在取样中切换，请重新取样")
		}
		delta := int(int16(uint16(seq) - uint16(s.hi)))
		if delta > 8192 || delta < -8192 {
			return errors.New("RTP 序号大幅跳变，请重新取样")
		}
		seq = s.hi + delta
		if seq > s.hi {
			s.hi = seq
		}
		if seq < s.lo {
			s.lo = seq
		}
	}
	if s.received[seq] {
		return nil
	}
	if len(s.received) >= 250000 {
		return errors.New("样本过大，请缩短取样时间")
	}
	s.received[seq] = true
	s.bytes += int64(len(p))
	s.frames[binary.BigEndian.Uint32(p[4:8])] = true
	return nil
}
func (s *sample) report(codec string, dt float64) Report {
	want := s.hi - s.lo + 1
	lost := want - len(s.received)
	return Report{
		Kbps: math.Round(float64(s.bytes)*8/dt) / 1000,
		FPS:  math.Round(float64(len(s.frames))/dt*100) / 100,
		Lost: lost, LossPercent: math.Round(float64(lost)/float64(want)*10000) / 100,
		Packets: len(s.received), Frames: len(s.frames), SampleSeconds: math.Round(dt*1000) / 1000,
		Transport: "RTP/TCP", Codec: codec,
	}
}
