// SPDX-License-Identifier: GPL-3.0-only

package routeload

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SingleConfig measures one authorized file download and, when available, the
// gateway observed through the caller's selected interface.
type SingleConfig struct {
	LimitMbps    int `json:"limitMbps,omitempty"`
	URL          string
	Authorized   bool
	Source       string
	GatewayProbe func(context.Context) (time.Duration, error)                `json:"-"`
	Lookup       func(context.Context, string, string) ([]netip.Addr, error) `json:"-"`
}

type SingleResult struct {
	DownloadedBytes   int64   `json:"downloadedBytes"`
	DownloadMbps      float64 `json:"downloadMbps"`
	ElapsedMs         int64   `json:"elapsedMs"`
	GatewayAvailable  bool    `json:"gatewayAvailable"`
	GatewayBaselineMs float64 `json:"gatewayBaselineMs"`
	GatewayP90Ms      float64 `json:"gatewayP90Ms"`
	GatewaySamples    int     `json:"gatewaySamples"`
	GatewayLoss       float64 `json:"gatewayLoss"`
	Limited           bool    `json:"limited"`
	Reason            string  `json:"reason,omitempty"`
	Conclusion        string  `json:"conclusion"`
}

type singleLimits struct {
	maxTime       time.Duration
	maxBytes      int64
	bytesPerSec   int64
	watchInterval time.Duration
	replyTimeout  time.Duration
}

type singleDependencies struct {
	lookup        func(context.Context, string, string) ([]netip.Addr, error)
	allowLoopback bool
	rootCAs       *x509.CertPool
}

var singleActive = make(chan struct{}, 1)

// RunSingle uses one short, capped HTTP/1.1 download from an operator-managed
// endpoint. It does not generate sessions or estimate router device capacity.
func RunSingle(ctx context.Context, cfg SingleConfig) (SingleResult, error) {
	limits, err := singleLimitsFor(cfg.LimitMbps)
	if err != nil {
		return SingleResult{}, err
	}
	select {
	case singleActive <- struct{}{}:
		defer func() { <-singleActive }()
	default:
		return SingleResult{}, errors.New("已有单机测速正在运行")
	}
	lookup := cfg.Lookup
	if lookup == nil {
		lookup = net.DefaultResolver.LookupNetIP
	}
	return runSingle(ctx, cfg, limits, singleDependencies{lookup: lookup})
}

func singleLimitsFor(limit int) (singleLimits, error) {
	if err := validateLimit(limit); err != nil {
		return singleLimits{}, err
	}
	if limit == 0 {
		limit = maxLimitMbps
	}
	return singleLimits{
		maxTime: 10 * time.Second, maxBytes: 50 << 20, bytesPerSec: int64(limit) * bytesPerMbps,
		watchInterval: 500 * time.Millisecond, replyTimeout: 450 * time.Millisecond,
	}, nil
}

func runSingle(parent context.Context, cfg SingleConfig, limits singleLimits, deps singleDependencies) (SingleResult, error) {
	var result SingleResult
	if !cfg.Authorized {
		return result, errors.New("请先确认该测速地址由您管理或已取得测试许可")
	}
	target, host, port, err := singleURL(cfg.URL)
	if err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(parent, limits.maxTime)
	defer cancel()
	pinned, err := resolveSingle(ctx, deps, host, target.Scheme == "http")
	if err != nil {
		return result, err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second, KeepAlive: -1}
	if cfg.Source != "" {
		source, err := netip.ParseAddr(cfg.Source)
		if err != nil || !source.Is4() || !(source.IsGlobalUnicast() || source.IsLinkLocalUnicast()) {
			return result, errors.New("所选网卡没有可用的 IPv4 地址")
		}
		dialer.LocalAddr = &net.TCPAddr{IP: source.AsSlice()}
	}
	baseline := make([]time.Duration, 0, 3)
	if cfg.GatewayProbe != nil {
		for i := 0; i < 3 && ctx.Err() == nil; i++ {
			if latency, ok := singleGatewayProbe(ctx, cfg.GatewayProbe, limits.replyTimeout); ok {
				baseline = append(baseline, latency)
			}
		}
		result.GatewayBaselineMs = singleMillis(singleP90(baseline))
	}
	if ctx.Err() != nil {
		return result, errors.New("开始下载前测试已停止")
	}
	transport := &http.Transport{
		Proxy:             nil,
		DisableKeepAlives: true,
		ForceAttemptHTTP2: false,
		TLSNextProto:      map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSClientConfig: &tls.Config{
			ServerName: host, RootCAs: deps.rootCAs, MinVersion: tls.VersionTLS12,
			NextProtos: []string{"http/1.1"},
		},
		TLSHandshakeTimeout:    2 * time.Second,
		ResponseHeaderTimeout:  3 * time.Second,
		MaxResponseHeaderBytes: 32 << 10,
		DisableCompression:     true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if address != net.JoinHostPort(host, port) {
				return nil, errors.New("测速连接目标已变化")
			}
			return dialer.DialContext(ctx, "tcp4", net.JoinHostPort(pinned.String(), port))
		},
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return result, errors.New("测速地址格式有误")
	}
	req.Header.Set("Range", "bytes=0-"+strconv.FormatInt(limits.maxBytes-1, 10))
	req.Header.Set("Accept-Encoding", "identity")
	req.Close = true
	resp, err := client.Do(req)
	if err != nil {
		switch {
		case parent.Err() != nil:
			return result, errors.New("测速已停止")
		case ctx.Err() != nil:
			return result, errors.New("连接测速地址超时")
		default:
			return result, errors.New("测速地址无法建立连接，请核对地址、端口和 HTTPS 证书")
		}
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		result.Limited = true
		result.Reason = "远端限流或拒绝下载（HTTP " + strconv.Itoa(resp.StatusCode) + "）"
		result.Conclusion = "请核对测速源的访问权限或限流设置。"
		return result, nil
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return result, errors.New("测速地址返回跳转，请填写实际文件地址")
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return result, errors.New("测速地址未返回可下载文件（HTTP " + strconv.Itoa(resp.StatusCode) + "）")
	}
	watchCtx, stopWatch := context.WithCancel(ctx)
	watch := make(chan singleGatewaySamples, 1)
	go func() {
		watch <- watchSingleGateway(watchCtx, cfg.GatewayProbe, limits)
	}()
	started := time.Now()
	result.DownloadedBytes, err = readSingle(ctx, resp.Body, limits)
	elapsed := time.Since(started)
	stopWatch()
	_ = resp.Body.Close()
	samples := <-watch
	result.ElapsedMs = elapsed.Milliseconds()
	result.DownloadMbps = singleDownloadMbps(result.DownloadedBytes, elapsed)
	result.GatewaySamples = samples.total
	if samples.total > 0 {
		result.GatewayLoss = float64(samples.total-len(samples.rtts)) / float64(samples.total)
	}
	result.GatewayAvailable = len(baseline) >= 2 && samples.total >= 3
	result.GatewayP90Ms = singleMillis(singleP90(samples.rtts))
	switch {
	case parent.Err() != nil:
		result.Reason = "测速已停止"
	case ctx.Err() != nil:
		result.Reason = "已达到单机测试时间上限"
	case err != nil:
		result.Reason = "远端连接提前结束，结果仅包含已下载的数据"
	case result.DownloadedBytes == limits.maxBytes:
		result.Reason = "已达到单机测试下载量上限"
	}
	result.Conclusion = singleConclusion(result, samples.total-len(samples.rtts), int64(cfg.LimitMbps)*bytesPerMbps)
	return result, nil
}

func singleDownloadMbps(bytes int64, elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return 0
	}
	return float64(bytes) * 8 / elapsed.Seconds() / 1e6
}

func singleURL(raw string) (*url.URL, string, string, error) {
	if len(raw) > 2048 {
		return nil, "", "", errors.New("测速地址过长")
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Fragment != "" || u.Opaque != "" {
		return nil, "", "", errors.New("请输入不含认证信息的 HTTP 或 HTTPS 测速文件地址")
	}
	host := u.Hostname()
	if len(host) == 0 || len(host) > 253 || strings.ContainsAny(host, ":%[]") {
		return nil, "", "", errors.New("测速地址应为 IPv4 或域名")
	}
	for _, ch := range host {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '-' || ch == '.') {
			return nil, "", "", errors.New("测速域名请使用 ASCII 域名格式")
		}
	}
	port := u.Port()
	if port == "" {
		port = "80"
		if u.Scheme == "https" {
			port = "443"
		}
	}
	if value, err := strconv.ParseUint(port, 10, 16); err != nil || value == 0 {
		return nil, "", "", errors.New("测速端口应为 1 至 65535")
	}
	return u, host, port, nil
}

func resolveSingle(ctx context.Context, deps singleDependencies, host string, privateOnly bool) (netip.Addr, error) {
	literal, err := netip.ParseAddr(host)
	addresses := []netip.Addr{literal}
	if err != nil {
		addresses, err = deps.lookup(ctx, "ip4", host)
		if err != nil {
			return netip.Addr{}, errors.New("测速域名无法解析为 IPv4 地址")
		}
	}
	for _, ip := range addresses {
		if deps.allowLoopback && ip.Is4() && ip.IsLoopback() {
			return ip, nil
		}
		if ip.Is4() && ip.IsGlobalUnicast() && (!privateOnly || ip.IsPrivate()) {
			return ip, nil
		}
	}
	if privateOnly {
		return netip.Addr{}, errors.New("HTTP 测速仅允许私有 IPv4 地址，外网自建测速源请使用 HTTPS")
	}
	return netip.Addr{}, errors.New("测速地址无可用 IPv4")
}

// Read and pace at most one small chunk at a time. A server which ignores the
// Range header still cannot extend the time or application byte budget.
func readSingle(ctx context.Context, body io.Reader, limits singleLimits) (int64, error) {
	var downloaded int64
	buf := make([]byte, 64<<10)
	readSize := max(int64(1), min(int64(len(buf)), limits.bytesPerSec/50))
	for downloaded < limits.maxBytes && ctx.Err() == nil {
		started := time.Now()
		n, err := body.Read(buf[:min(readSize, limits.maxBytes-downloaded)])
		downloaded += int64(n)
		if n > 0 && !waitSingle(ctx, time.Duration(n)*time.Second/time.Duration(limits.bytesPerSec)-time.Since(started)) {
			return downloaded, ctx.Err()
		}
		if err == io.EOF {
			return downloaded, nil
		}
		if err != nil {
			return downloaded, err
		}
	}
	return downloaded, ctx.Err()
}

type singleGatewaySamples struct {
	total int
	rtts  []time.Duration
}

func singleGatewayProbe(ctx context.Context, probe func(context.Context) (time.Duration, error), timeout time.Duration) (time.Duration, bool) {
	obs, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	rtt, err := probe(obs)
	return rtt, err == nil && rtt > 0 && obs.Err() == nil
}

func watchSingleGateway(ctx context.Context, probe func(context.Context) (time.Duration, error), limits singleLimits) singleGatewaySamples {
	var samples singleGatewaySamples
	if probe == nil {
		return samples
	}
	for ctx.Err() == nil {
		started := time.Now()
		rtt, ok := singleGatewayProbe(ctx, probe, limits.replyTimeout)
		if ctx.Err() != nil {
			break
		}
		samples.total++
		if ok {
			samples.rtts = append(samples.rtts, rtt)
		}
		if !waitSingle(ctx, limits.watchInterval-time.Since(started)) {
			break
		}
	}
	return samples
}

func waitSingle(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func singleP90(values []time.Duration) time.Duration {
	if len(values) == 0 {
		return 0
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	return values[(len(values)*9+9)/10-1]
}

func singleMillis(value time.Duration) float64 { return float64(value) / float64(time.Millisecond) }

func singleConclusion(result SingleResult, missing int, bytesPerSec int64) string {
	if result.DownloadedBytes == 0 {
		return "测速源未返回可测的文件内容。"
	}
	if !result.GatewayAvailable {
		return "本轮网关样本不足，仅报告已测到的综合下载速率。"
	}
	if missing >= 3 || result.GatewayP90Ms > 100 || result.GatewayP90Ms > 40 && result.GatewayP90Ms > 2.5*result.GatewayBaselineMs {
		return "下载期间网关延迟或丢包明显，建议检查光猫、主路由负载与队列管理（SQM）。"
	}
	if result.DownloadMbps < float64(bytesPerSec)*8/1e6*0.6 {
		return "远端测速源或宽带出口可能受限，本轮网关未见明显卡顿。"
	}
	return "本轮网关延迟平稳，下载速率以本次限量测试为准。"
}
