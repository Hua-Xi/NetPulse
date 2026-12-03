// Package cctvwall bridges selected camera tracks to the local dashboard.
package cctvwall

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"net/url"
	"netpulse/internal/cctvprov"
	"netpulse/internal/probeclock"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func Snapshot(ctx context.Context, d cctvprov.Device, c cctvprov.Credentials) ([]byte, error) {
	var vendorPath string
	switch strings.ToLower(d.Vendor) {
	case "hikvision":
		vendorPath = "/ISAPI/Streaming/channels/101/picture"
	case "dahua":
		vendorPath = "/cgi-bin/snapshot.cgi"
	}
	probe := ctx
	if vendorPath != "" {
		var cancel context.CancelFunc
		probe, cancel = context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
	}
	uri, err := cctvprov.SnapshotURI(probe, d, c)
	if err == nil {
		var image []byte
		image, err = snapshotJPEG(probe, d, c, uri)
		if err == nil {
			return image, nil
		}
	}
	if vendorPath == "" || ctx.Err() != nil || cctvprov.AuthenticationFailed(err) {
		return nil, err
	}
	image, err := snapshotJPEG(ctx, d, c, vendorPath)
	var status cctvprov.HTTPStatusError
	if strings.EqualFold(d.Vendor, "hikvision") && errors.As(err, &status) && status.Status == http.StatusNotFound {
		return snapshotJPEG(ctx, d, c, "/ISAPI/Streaming/channels/1/picture")
	}
	return image, err
}

func snapshotJPEG(ctx context.Context, d cctvprov.Device, c cctvprov.Credentials, uri string) ([]byte, error) {
	b, err := cctvprov.Fetch(ctx, d, c, "GET", uri, "", nil, 8<<20)
	if err != nil {
		return nil, err
	}
	info, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil || info.Width > 8192 || info.Height > 8192 || info.Width*info.Height > 32<<20 {
		return nil, errors.New("摄像头没有返回可用的 JPEG 抓图")
	}
	return b, nil
}

type Stream struct {
	URL    string
	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

func (s *Stream) Close() { s.once.Do(s.cancel); <-s.done }
func Open(parent context.Context, d cctvprov.Device, cr cctvprov.Credentials, main bool) (*Stream, error) {
	if _, e := d.Endpoint(); e != nil {
		return nil, e
	}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return nil, e
	}
	var token [24]byte
	if _, e = rand.Read(token[:]); e != nil {
		ln.Close()
		return nil, e
	}
	path := "/v/" + hex.EncodeToString(token[:])
	ctx, cancel := context.WithCancel(parent)
	s := &Stream{URL: "http://" + ln.Addr().String() + path, cancel: cancel, done: make(chan struct{})}
	var used atomic.Bool
	var handlers sync.WaitGroup
	srv := &http.Server{ReadHeaderTimeout: 3 * time.Second, IdleTimeout: 5 * time.Second, MaxHeaderBytes: 16384, BaseContext: func(net.Listener) context.Context { return ctx }}
	srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path || r.Host != ln.Addr().String() {
			http.NotFound(w, r)
			return
		}
		if r.Method == "OPTIONS" && r.Header.Get("Access-Control-Request-Method") == "GET" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET")
			w.Header().Set("Access-Control-Allow-Private-Network", "true")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method != "GET" || used.Swap(true) {
			http.NotFound(w, r)
			return
		}
		handlers.Add(1)
		defer handlers.Done()
		defer cancel()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		enc := json.NewEncoder(w)
		rc := http.NewResponseController(w)
		err := play(r.Context(), d, cr, main, func(f frame) error {
			rc.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if e := enc.Encode(f); e != nil {
				return e
			}
			return rc.Flush()
		})
		if err != nil && r.Context().Err() == nil {
			enc.Encode(map[string]string{"error": err.Error()})
			rc.Flush()
		}
	})
	go func() { srv.Serve(ln) }()
	go func() {
		defer close(s.done)
		t := time.NewTimer(30 * time.Second)
		defer t.Stop()
		select {
		case <-t.C:
			if used.Load() {
				<-ctx.Done()
			}
		case <-ctx.Done():
		}
		cancel()
		grace, stop := context.WithTimeout(context.Background(), 4*time.Second)
		defer stop()
		srv.Shutdown(grace)
		srv.Close()
		handlers.Wait()
	}()
	return s, nil
}

type frame struct {
	Codec     string  `json:"codec"`
	Key       bool    `json:"key"`
	Timestamp int64   `json:"timestamp"`
	Data      []byte  `json:"data"`
	FPS       float64 `json:"fps"`
	Mbps      float64 `json:"mbps"`
	Dropped   uint64  `json:"dropped"`
}
type track struct {
	pt                   int
	codec, control, fmtp string
}

func video(s string) (track, error) {
	var tracks []track
	var active []int
	for _, line := range strings.Split(s, "\n") {
		l := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(l, "m="):
			active = nil
			f := strings.Fields(l)
			if len(f) >= 4 && f[0] == "m=video" {
				for _, v := range f[3:] {
					pt, e := strconv.Atoi(v)
					if e == nil {
						active = append(active, len(tracks))
						t := track{pt: pt}
						if pt == 26 {
							t.codec = "JPEG"
						}
						tracks = append(tracks, t)
					}
				}
			}
		case strings.HasPrefix(l, "a=control:"):
			for _, i := range active {
				tracks[i].control = strings.TrimPrefix(l, "a=control:")
			}
		default:
			for _, i := range active {
				t := &tracks[i]
				id := strconv.Itoa(t.pt) + " "
				if strings.HasPrefix(l, "a=rtpmap:"+id) {
					name, _, _ := strings.Cut(strings.TrimPrefix(l, "a=rtpmap:"+id), "/")
					t.codec = strings.ToUpper(name)
				}
				if strings.HasPrefix(l, "a=fmtp:"+id) {
					t.fmtp = strings.TrimPrefix(l, "a=fmtp:"+id)
				}
			}
		}
	}
	for _, kind := range []string{"H264", "JPEG"} {
		for _, t := range tracks {
			if t.codec == kind {
				return t, nil
			}
		}
	}
	return track{}, errors.New("这路码流的编码不适合浏览器实时播放，可切换秒级抓图")
}
func play(ctx context.Context, d cctvprov.Device, cred cctvprov.Credentials, main bool, send func(frame) error) error {
	raw, e := cctvprov.StreamURI(ctx, d, cred, main)
	if e != nil {
		return e
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "rtsp" || u.Hostname() != d.IP || u.User != nil {
		return errors.New("摄像头返回了不合适的 RTSP 地址")
	}
	cn, e := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp", address(u))
	if e != nil {
		return cctvprov.ConnectionError(e)
	}
	defer cn.Close()
	stop := context.AfterFunc(ctx, func() { cn.Close() })
	defer stop()
	cn.SetDeadline(time.Now().Add(8 * time.Second))
	c := client{ctx: ctx, Conn: cn, r: bufio.NewReader(cn), cred: cred}
	r, e := c.ok("DESCRIBE", raw, "Accept: application/sdp\r\n")
	if e != nil {
		return e
	}
	t, e := video(string(r.body))
	if e != nil {
		return e
	}
	base := u
	if v := r.h["content-base"]; v != "" {
		base, e = resolve(u, v)
		if e != nil {
			return e
		}
	} else if !strings.HasSuffix(u.Path, "/") {
		copy := *u
		copy.Path += "/"
		base = &copy
	}
	tu, e := resolve(base, t.control)
	if e != nil {
		return e
	}
	r, e = c.ok("SETUP", tu.String(), "Transport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n")
	if e != nil {
		return e
	}
	interval := heartbeat(r.h["session"])
	c.sid, _, _ = strings.Cut(r.h["session"], ";")
	if c.sid == "" {
		return bad
	}
	ch := 0
	if _, v, ok := strings.Cut(r.h["transport"], "interleaved="); ok {
		p, _, _ := strings.Cut(v, "-")
		ch, e = strconv.Atoi(p)
		if e != nil || ch < 0 || ch > 255 {
			return bad
		}
	}
	if _, e = c.ok("PLAY", raw, ""); e != nil {
		return e
	}
	a := assembler{codec: t.codec}
	for _, f := range strings.Split(t.fmtp, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(f), "=")
		if ok && k == "sprop-parameter-sets" {
			for _, str := range strings.Split(v, ",") {
				b, e := base64.StdEncoding.DecodeString(str)
				if e == nil && len(b) > 0 {
					a.param(b)
				}
			}
		}
	}
	start := probeclock.Now()
	var total, frames uint64
	var h [4]byte
	lastFrame := time.Now()
	nextHeartbeat := lastFrame.Add(interval)
	var releaseHeartbeat func()
	defer func() {
		if releaseHeartbeat != nil {
			releaseHeartbeat()
		}
	}()
	for {
		if time.Since(lastFrame) > 8*time.Second {
			return errors.New("这路码流持续没有完整画面，可切换抓图")
		}
		cn.SetReadDeadline(time.Now().Add(8 * time.Second))
		if _, e = io.ReadFull(c.r, h[:]); e != nil {
			return errors.New("码流中断，可切换抓图或重新连接")
		}
		if cctvprov.Blocked(d.IP) {
			return errors.New("这台设备已暂停登录")
		}
		if time.Now().After(nextHeartbeat) && string(h[:]) != "RTSP" {
			if releaseHeartbeat != nil {
				return errors.New("摄像头没有确认上次保活")
			}
			releaseHeartbeat, e = cctvprov.AcquireLogin(ctx, d.IP)
			if e != nil {
				return e
			}
			cn.SetWriteDeadline(time.Now().Add(4 * time.Second))
			if e := c.keepalive(raw); e != nil {
				return errors.New("维持码流连接失败")
			}
			nextHeartbeat = time.Now().Add(interval)
		}
		if string(h[:]) == "RTSP" {
			if e := controlReply(c.r, d.IP); e != nil {
				return e
			}
			if releaseHeartbeat != nil {
				releaseHeartbeat()
				releaseHeartbeat = nil
			}
			continue
		}
		if h[0] != '$' {
			return bad
		}
		p := make([]byte, int(binary.BigEndian.Uint16(h[2:])))
		if _, e = io.ReadFull(c.r, p); e != nil {
			return bad
		}
		if int(h[1]) != ch || len(p) < 12 || int(p[1]&127) != t.pt {
			continue
		}
		total += uint64(len(p))
		f, ok := a.packet(p)
		if ok {
			lastFrame = time.Now()
			frames++
			secs := max(0.001, probeclock.Since(start).Seconds())
			f.Mbps = float64(total) * 8 / (secs * 1e6)
			f.FPS = float64(frames) / secs
			if e = send(f); e != nil {
				return e
			}
		}
	}
}

func (s *Stream) Done() <-chan struct{} { return s.done }

// FirstPreviewFrame waits for a complete video frame using the normal substream.
func FirstPreviewFrame(ctx context.Context, d cctvprov.Device, cred cctvprov.Credentials) error {
	first := errors.New("received first video frame")
	err := play(ctx, d, cred, false, func(f frame) error {
		if len(f.Data) > 0 {
			return first
		}
		return nil
	})
	if errors.Is(err, first) {
		return nil
	}
	if err == nil {
		return io.ErrUnexpectedEOF
	}
	return err
}
