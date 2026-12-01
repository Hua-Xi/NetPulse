// Package speedtest provides bounded, operator-initiated network measurements.
package speedtest

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type Config struct {
	Source      string `json:"source"`
	DownloadURL string `json:"downloadUrl"`
	UploadURL   string `json:"uploadUrl"`
	Seconds     int    `json:"seconds"`
	Streams     int    `json:"streams"`
	RateMbps    int    `json:"rateMbps"`
}
type Measurement struct {
	Mbps    float64 `json:"mbps"`
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds"`
	Note    string  `json:"note"`
}
type Result struct {
	Download  Measurement `json:"download"`
	Upload    Measurement `json:"upload"`
	LatencyMs float64     `json:"latencyMs"`
	JitterMs  float64     `json:"jitterMs"`
	Samples   int         `json:"samples"`
	Note      string      `json:"note"`
}

func rounded(n float64) float64 { return math.Round(n*1000) / 1000 }
func validURL(raw string) bool {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 2048 || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") || u.User != nil || u.Fragment != "" {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		return err == nil && port > 0
	}
	return true
}

// Resolve uses the phone's current link and DNS servers. Tests can supply a
// loopback resolver independent of the host machine's network configuration.
type Engine struct {
	Resolve func(context.Context, string) ([]net.IPAddr, error)
	roots   *x509.CertPool
}

func (e Engine) dial(ctx context.Context, network, address string) (net.Conn, error) {
	var d net.Dialer
	ctx, done := context.WithTimeout(ctx, 3*time.Second)
	defer done()
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	if e.Resolve == nil || net.ParseIP(host) != nil {
		return d.DialContext(ctx, network, address)
	}
	ips, err := e.Resolve(ctx, host)
	if err != nil {
		return nil, err
	}
	err = errors.New("域名没有可用地址")
	for i, ip := range ips {
		end, _ := ctx.Deadline()
		sub, cancel := context.WithTimeout(ctx, time.Until(end)/time.Duration(len(ips)-i))
		conn, dialErr := d.DialContext(sub, network, net.JoinHostPort(ip.String(), port))
		cancel()
		if dialErr == nil {
			return conn, nil
		}
		err = dialErr
		if ctx.Err() != nil {
			break
		}
	}
	return nil, err
}
func (e Engine) client() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			DisableCompression:     true,
			TLSClientConfig:        &tls.Config{RootCAs: e.roots, MinVersion: tls.VersionTLS12},
			DialContext:            e.dial,
			TLSHandshakeTimeout:    3 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
func (e Engine) Run(ctx context.Context, c Config) (Result, error) {
	var r Result
	if c.Seconds == 0 {
		c.Seconds = 5
	}
	if c.Streams == 0 {
		c.Streams = 2
	}
	if c.Seconds < 1 || c.Seconds > 15 || c.Streams < 1 || c.Streams > 4 {
		return r, errors.New("每个方向限 1–15 秒，并发限 1–4 路")
	}
	switch c.Source {
	case "cloudflare":
		c.DownloadURL = "https://speed.cloudflare.com/__down?bytes=1048576"
		c.UploadURL = "https://speed.cloudflare.com/__up"
	case "ovh":
		c.DownloadURL = "https://proof.ovh.net/files/1Mb.dat"
		c.UploadURL = ""
	case "", "custom":
		if !validURL(c.DownloadURL) || (c.UploadURL != "" && !validURL(c.UploadURL)) {
			return r, errors.New("请填写完整的 HTTP(S) 测速地址，地址里不能带账号密码")
		}
	default:
		return r, errors.New("未知测速源")
	}
	if c.RateMbps == 0 {
		c.RateMbps = 100
	}
	if c.RateMbps < 1 || c.RateMbps > 500 {
		return r, errors.New("每方向限速应为 1–500 Mbps")
	}
	cl := e.client()
	defer cl.CloseIdleConnections()
	r.LatencyMs, r.JitterMs, r.Samples = idleHTTP(ctx, cl, c.DownloadURL)
	r.Download = measure(ctx, cl, c.DownloadURL, false, c)
	if c.UploadURL != "" && ctx.Err() == nil {
		r.Upload = measure(ctx, cl, c.UploadURL, true, c)
	} else {
		r.Upload.Note = "此测速源未配置上传接口，跳过上行"
	}
	r.Note = "速率按每个方向的 HTTP 有效字节计算；空载时延为同一下载地址的 HEAD 响应时间，抖动为相邻响应时间差的均值。每方向最多 64 MiB。"
	if r.Samples < 2 {
		r.Note += " 空载有效样本不足。"
	}
	return r, ctx.Err()
}

func idleHTTP(ctx context.Context, cl *http.Client, src string) (float64, float64, int) {
	var mean, delta, last float64
	var samples int
	// Warm the connection before measuring variation.
	for i := 0; i <= 5; i++ {
		sub, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
		req, err := http.NewRequestWithContext(sub, http.MethodHead, src, nil)
		if err != nil {
			cancel()
			break
		}
		start := time.Now()
		resp, err := cl.Do(req)
		ms := float64(time.Since(start)) / float64(time.Millisecond)
		if err != nil {
			cancel()
			break
		}
		resp.Body.Close()
		cancel()
		if resp.StatusCode < 200 || resp.StatusCode >= 400 {
			break
		}
		if i == 0 {
			continue
		}
		if samples > 0 {
			delta += math.Abs(last - ms)
		}
		last = ms
		mean += ms
		samples++
	}
	if samples > 0 {
		mean /= float64(samples)
	}
	if samples > 1 {
		delta /= float64(samples - 1)
	}
	return rounded(mean), rounded(delta), samples
}

// A single pacer shares the chosen budget across all concurrent HTTP streams.
type limiter struct {
	mu   sync.Mutex
	next time.Time
	rate int
}
type rateReader struct {
	ctx   context.Context
	src   io.Reader
	limit *limiter
}

func (r *rateReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.src.Read(p[:min(len(p), 32768, r.limit.rate/50)])
	if n == 0 {
		return n, err
	}
	r.limit.mu.Lock()
	earliest := time.Now().Add(-20 * time.Millisecond)
	if r.limit.next.Before(earliest) {
		r.limit.next = earliest
	}
	r.limit.next = r.limit.next.Add(time.Duration(float64(n) * float64(time.Second) / float64(r.limit.rate)))
	delay := time.Until(r.limit.next)
	r.limit.mu.Unlock()
	if delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-r.ctx.Done():
			return 0, r.ctx.Err()
		case <-t.C:
		}
	}
	return n, err
}

type counted struct {
	r io.Reader
	n atomic.Int64
}

func (c *counted) Read(p []byte) (int, error) { n, e := c.r.Read(p); c.n.Add(int64(n)); return n, e }
func measure(parent context.Context, c *http.Client, src string, upload bool, cfg Config) Measurement {
	ctx, stop := context.WithTimeout(parent, time.Duration(cfg.Seconds)*time.Second)
	defer stop()
	start := time.Now()
	chunk := int64(min(1<<20, max(1024, cfg.RateMbps*125000/(cfg.Streams*4))))
	budget := &limiter{rate: cfg.RateMbps * 125000, next: start}
	type partial struct {
		n    int64
		note string
	}
	results := make(chan partial, cfg.Streams)
	for i := 0; i < cfg.Streams; i++ {
		go func() {
			var p partial
			defer func() { results <- p }()
			var payload []byte
			if upload {
				payload = make([]byte, chunk)
			}
			for count := 0; count < min(256, int((64<<20)/chunk)/cfg.Streams) && ctx.Err() == nil; count++ {
				method := "GET"
				var body io.Reader
				if upload {
					method = "POST"
					body = &counted{r: &rateReader{ctx: ctx, src: bytes.NewReader(payload), limit: budget}}
				}
				req, e := http.NewRequestWithContext(ctx, method, src, body)
				if e != nil {
					p.note = "测速地址无效"
					return
				}
				if upload {
					req.ContentLength = chunk
					req.Header.Set("Content-Type", "application/octet-stream")
				}
				res, e := c.Do(req)
				if e != nil {
					if ctx.Err() == nil {
						p.note = "连接失败，请核对网络和测速源"
					}
					return
				}
				if res.StatusCode < 200 || res.StatusCode >= 300 {
					res.Body.Close()
					p.note = fmt.Sprintf("测速源返回 HTTP %d", res.StatusCode)
					return
				}
				if upload {
					// Count bytes actually consumed by the HTTP transport. A premature 2xx response is not an upload acknowledgement.
					if b, ok := body.(*counted); ok && b.n.Load() == chunk {
						p.n += chunk
					} else {
						res.Body.Close()
						p.note = "测速源未完整接收上传数据"
						return
					}
					_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 2048))
				} else {
					n, err := io.Copy(io.Discard, &rateReader{ctx: ctx, src: io.LimitReader(res.Body, chunk), limit: budget})
					p.n += n
					if n == 0 || err != nil {
						res.Body.Close()
						if ctx.Err() == nil {
							p.note = "测速源没有返回完整的数据流"
						}
						return
					}
				}
				res.Body.Close()
			}
		}()
	}
	r := Measurement{}
	for i := 0; i < cfg.Streams; i++ {
		p := <-results
		r.Bytes += p.n
		if p.note != "" {
			r.Note = p.note
		}
	}
	d := time.Since(start).Seconds()
	r.Seconds = rounded(d)
	r.Mbps = rounded(float64(r.Bytes) * 8 / d / 1e6)
	if r.Bytes == 0 && r.Note == "" {
		r.Note = "限时内未收到有效数据"
	}
	return r
}
