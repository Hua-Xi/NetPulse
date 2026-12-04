// Package cctv provides bounded, operator-selected LAN camera operations.
package cctv

import (
	"bytes"
	"context"
	"crypto/md5" // HTTP Digest for legacy cameras.
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"netpulse.mobile/internal/cctvguard"
	"regexp"
	"strings"
	"time"
)

type Device struct {
	URL      string `json:"url"`
	Vendor   string `json:"vendor"`
	Channel  int    `json:"channel"`
	User     string `json:"user"`
	Password string `json:"password"`
}
type camera struct {
	Device
	origin       *url.URL
	client       *http.Client
	requireLogin bool
	nvrChallenge *string
}

var transport = &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 4 * time.Second}).DialContext, MaxIdleConns: 16, IdleConnTimeout: 20 * time.Second, TLSHandshakeTimeout: 4 * time.Second}
var httpClient = &http.Client{Timeout: 8 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (d Device) open(allowLocal bool) (*camera, error) {
	u, e := url.Parse(d.URL)
	if e != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return nil, errors.New("请输入设备的 HTTP 或 HTTPS 局域网地址")
	}
	ip, e := netip.ParseAddr(u.Hostname())
	if e != nil || !(ip.IsPrivate() || ip.IsLinkLocalUnicast() || allowLocal && ip.IsLoopback()) {
		return nil, errors.New("设备地址须为局域网 IP")
	}
	if d.Channel == 0 {
		d.Channel = 1
	}
	if d.Channel < 1 || d.Channel > 512 {
		return nil, errors.New("通道号应为 1 至 512")
	}
	if d.Vendor != "onvif" && d.Vendor != "hikvision" && d.Vendor != "dahua" {
		return nil, errors.New("不支持的设备类型")
	}
	if len(d.User) > 128 || len(d.Password) > 512 {
		return nil, errors.New("凭据过长")
	}
	return &camera{Device: d, origin: u, client: httpClient}, nil
}

var pairs = regexp.MustCompile(`(?i)([a-z0-9_-]+)\s*=\s*(?:"([^"]*)"|([^,\s]+))`)

func auth(header string, req *http.Request, user, pass string) error {
	scheme, rest, _ := strings.Cut(header, " ")
	if strings.EqualFold(scheme, "Basic") {
		req.SetBasicAuth(user, pass)
		return nil
	}
	if !strings.EqualFold(scheme, "Digest") {
		return errors.New("设备没有提供支持的认证方式")
	}
	p := map[string]string{}
	for _, m := range pairs.FindAllStringSubmatch(rest, -1) {
		v := m[2]
		if v == "" {
			v = m[3]
		}
		p[strings.ToLower(m[1])] = v
	}
	algo := strings.ToUpper(p["algorithm"])
	h := func(s string) string {
		if strings.HasPrefix(algo, "SHA-256") {
			b := sha256.Sum256([]byte(s))
			return hex.EncodeToString(b[:])
		}
		b := md5.Sum([]byte(s))
		return hex.EncodeToString(b[:])
	}
	if p["nonce"] == "" || (algo != "" && algo != "MD5" && algo != "SHA-256" && algo != "MD5-SESS" && algo != "SHA-256-SESS") {
		return errors.New("不支持的 Digest 参数")
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return e
	}
	cn := hex.EncodeToString(random[:])
	nc := "00000001"
	uri := req.URL.RequestURI()
	ha1 := h(user + ":" + p["realm"] + ":" + pass)
	if strings.HasSuffix(algo, "-SESS") {
		ha1 = h(ha1 + ":" + p["nonce"] + ":" + cn)
	}
	tail := h(req.Method + ":" + uri)
	digest := h(ha1 + ":" + p["nonce"] + ":" + tail)
	q := func(v string) string { return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(v) + `"` }
	fields := []string{"username=" + q(user), "realm=" + q(p["realm"]), "nonce=" + q(p["nonce"]), "uri=" + q(uri)}
	if p["qop"] != "" {
		ok := false
		for _, v := range strings.Split(p["qop"], ",") {
			if strings.TrimSpace(v) == "auth" {
				ok = true
			}
		}
		if !ok {
			return errors.New("不支持的 Digest qop")
		}
		fields = append(fields, "qop=auth", "nc="+nc, "cnonce="+q(cn))
		digest = h(ha1 + ":" + p["nonce"] + ":" + nc + ":" + cn + ":auth:" + tail)
	} else if strings.HasSuffix(algo, "-SESS") {
		fields = append(fields, "cnonce="+q(cn))
	}
	fields = append(fields, "response="+q(digest))
	if algo != "" {
		fields = append(fields, "algorithm="+algo)
	}
	if p["opaque"] != "" {
		fields = append(fields, "opaque="+q(p["opaque"]))
	}
	req.Header.Set("Authorization", "Digest "+strings.Join(fields, ", "))
	return nil
}
func (c *camera) request(ctx context.Context, method, path, ct string, data []byte, limit int64) ([]byte, error) {
	rel, e := url.Parse(path)
	if e != nil {
		return nil, errors.New("设备返回的路径无效")
	}
	u := c.origin.ResolveReference(rel)
	if u.User != nil || u.Host != c.origin.Host || u.Scheme != c.origin.Scheme {
		return nil, errors.New("设备返回了其他地址，已停止请求")
	}
	send := func(challenge string) (*http.Response, error) {
		req, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(data))
		if e != nil {
			return nil, e
		}
		if method == http.MethodPut && path == hikIPAddressPath {
			req.GetBody = nil
			req.Close = true
		}
		if ct != "" {
			req.Header.Set("Content-Type", ct)
		}
		if challenge != "" {
			if e = auth(challenge, req, c.User, c.Password); e != nil {
				return nil, e
			}
		}
		res, e := c.client.Do(req)
		if e != nil {
			return nil, errCameraConnection
		}
		return res, nil
	}
	initial := ""
	if c.nvrChallenge != nil {
		initial = *c.nvrChallenge
	}
	res, e := send(initial)
	if e != nil {
		return nil, e
	}
	if c.requireLogin && res.StatusCode != http.StatusUnauthorized {
		res.Body.Close()
		return nil, errors.New("设备未提供受保护的管理接口，请使用原厂找回流程")
	}
	if res.StatusCode == http.StatusUnauthorized && c.User != "" && initial == "" {
		challenge := res.Header.Get("WWW-Authenticate")
		if challenge != "" {
			for _, v := range res.Header.Values("WWW-Authenticate") {
				if strings.HasPrefix(strings.ToLower(v), "digest ") {
					challenge = v
					break
				}
			}
			first, _ := io.ReadAll(io.LimitReader(res.Body, 8192))
			res.Body.Close()
			if authRejected(first) {
				return nil, c.reject()
			}
			if c.requireLogin && !strings.HasPrefix(strings.ToLower(challenge), "digest ") && !(u.Scheme == "https" && strings.HasPrefix(strings.ToLower(challenge), "basic ")) {
				return nil, errors.New("读取恢复二维码需要 Digest 认证或受信任的 HTTPS")
			}
			if c.nvrChallenge != nil {
				*c.nvrChallenge = challenge
			}
			res, e = send(challenge)
			if e != nil {
				return nil, e
			}
		}
	}
	defer res.Body.Close()
	payload, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || int64(len(payload)) > limit {
		return nil, errCameraResponse
	}
	sample := payload
	if len(sample) > 8192 {
		sample = sample[:8192]
	}
	msg := strings.ToLower(string(sample))
	if res.StatusCode == 401 || res.StatusCode == 423 || authRejected(sample) {
		return nil, c.reject()
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, httpFailure(res.StatusCode)
	}
	if strings.Contains(msg, "<soap:fault") || strings.Contains(msg, "<s:fault") || strings.HasPrefix(strings.TrimSpace(msg), "error") {
		return nil, errUnsupported
	}
	return payload, nil
}

func authRejected(b []byte) bool {
	s := strings.ToLower(string(b))
	for _, v := range []string{"userlocked", "account locked", "accountlocked", "notauthorized", "userislocked", "loginlocked", "userslocked", "user is locked", "accountblacklist", ">locked<"} {
		if strings.Contains(s, v) {
			return true
		}
	}
	return strings.TrimSpace(s) == "locked"
}
func (c *camera) reject() error {
	cctvguard.Trip(c.origin.Hostname())
	return errCameraAuthRejected
}

var errCameraAuthRejected = errors.New("设备拒绝认证或已锁定，已停止该设备后续请求")
var errCameraConnection = errors.New("连接设备失败或超时")
var errCameraResponse = errors.New("设备响应过大或读取失败")

var errUnsupported = errors.New("设备拒绝此功能或配置")

type httpFailure int

func (h httpFailure) Error() string { return fmt.Sprintf("设备返回 HTTP %d", int(h)) }
