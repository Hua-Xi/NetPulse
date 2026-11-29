// Package speedtest provides bounded, operator-initiated network measurements.
package speedtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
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
	PublicIP    bool   `json:"publicIp"`
}
type Measurement struct {
	Mbps    float64 `json:"mbps"`
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds"`
	Note    string  `json:"note"`
}
type Result struct {
	Download Measurement `json:"download"`
	Upload   Measurement `json:"upload"`
	IPv4     string      `json:"ipv4"`
	IPv6     string      `json:"ipv6"`
	Note     string      `json:"note"`
}

func rounded(n float64) float64 { return math.Round(n*1000) / 1000 }
func validURL(raw string) bool {
	u, e := url.Parse(raw)
	return e == nil && len(raw) <= 2048 && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.Fragment == ""
}
func client() *http.Client {
	return &http.Client{Transport: &http.Transport{DisableCompression: true, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext, TLSHandshakeTimeout: 3 * time.Second, MaxResponseHeaderBytes: 64 << 10}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func Run(ctx context.Context, c Config) (Result, error) {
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
	case "", "cloudflare":
		c.DownloadURL = "https://speed.cloudflare.com/__down?bytes=1048576"
		c.UploadURL = "https://speed.cloudflare.com/__up"
	case "ovh":
		c.DownloadURL = "https://proof.ovh.net/files/1Mb.dat"
		c.UploadURL = ""
	case "custom":
		if !validURL(c.DownloadURL) || (c.UploadURL != "" && !validURL(c.UploadURL)) {
			return r, errors.New("请填写完整的 HTTP(S) 测速地址，地址里不能带账号密码")
		}
	default:
		return r, errors.New("未知测速源")
	}
	cl := client()
	defer cl.CloseIdleConnections()
	var wg sync.WaitGroup
	if c.PublicIP {
		wg.Add(2)
		go func() { defer wg.Done(); r.IPv4 = egress(ctx, cl, "https://api.ipify.org", true) }()
		go func() { defer wg.Done(); r.IPv6 = egress(ctx, cl, "https://api6.ipify.org", false) }()
	}
	r.Download = measure(ctx, cl, c.DownloadURL, false, c)
	if c.UploadURL != "" && ctx.Err() == nil {
		r.Upload = measure(ctx, cl, c.UploadURL, true, c)
	} else {
		r.Upload.Note = "此测速源未配置上传接口，跳过上行"
	}
	wg.Wait()
	r.Note = "显示实际 HTTP 有效吞吐，受测速源、路由与本机负载影响。"
	if c.PublicIP && (r.IPv4 == "" || r.IPv6 == "") {
		r.Note += " 部分公网出口未测到。"
	}
	return r, ctx.Err()
}
func egress(ctx context.Context, c *http.Client, src string, v4 bool) string {
	ctx, stop := context.WithTimeout(ctx, 4*time.Second)
	defer stop()
	req, e := http.NewRequestWithContext(ctx, "GET", src, nil)
	if e != nil {
		return ""
	}
	res, e := c.Do(req)
	if e != nil {
		return ""
	}
	defer res.Body.Close()
	b, e := io.ReadAll(io.LimitReader(res.Body, 65))
	ip, e2 := netip.ParseAddr(strings.TrimSpace(string(b)))
	if e != nil || res.StatusCode != 200 || len(b) > 64 || e2 != nil || ip.Is4() != v4 || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return ""
	}
	return ip.String()
}

type counted struct {
	r *bytes.Reader
	n atomic.Int64
}

func (c *counted) Read(p []byte) (int, error) { n, e := c.r.Read(p); c.n.Add(int64(n)); return n, e }
func measure(parent context.Context, c *http.Client, src string, upload bool, cfg Config) Measurement {
	ctx, stop := context.WithTimeout(parent, time.Duration(cfg.Seconds)*time.Second)
	defer stop()
	start := time.Now()
	const chunk = 1 << 20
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
			for count := 0; count < 64/cfg.Streams && ctx.Err() == nil; count++ {
				method := "GET"
				var body io.Reader
				if upload {
					method = "POST"
					body = &counted{r: bytes.NewReader(payload)}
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
					n, err := io.Copy(io.Discard, io.LimitReader(res.Body, chunk))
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
