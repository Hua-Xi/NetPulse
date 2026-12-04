package cctvprov

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

var camHTTP = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		Proxy:                  nil,
		DialContext:            (&net.Dialer{Timeout: 4 * time.Second}).DialContext,
		TLSHandshakeTimeout:    4 * time.Second,
		MaxIdleConns:           16,
		IdleConnTimeout:        15 * time.Second,
		MaxResponseHeaderBytes: 32768,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type HTTPStatusError struct{ Status int }

func (e HTTPStatusError) Error() string {
	if e.Status == http.StatusForbidden {
		return "设备返回 HTTP 403，账号没有访问此接口的权限"
	}
	return fmt.Sprintf("设备返回 HTTP %d，检查权限和接口支持情况", e.Status)
}

func AuthenticationFailed(err error) bool {
	var status HTTPStatusError
	return errors.Is(err, errLocked) || (errors.As(err, &status) && status.Status == http.StatusForbidden)
}

// ConnectionError reports the network cause without leaking request URLs or credentials.
func ConnectionError(err error) error {
	var certificate *tls.CertificateVerificationError
	var record tls.RecordHeaderError
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.As(err, &certificate):
		return errors.New("设备 HTTPS 证书校验失败，请检查信任链、有效期和设备地址")
	case errors.As(err, &record):
		return errors.New("设备端口未完成 HTTPS 握手，请核对 HTTP/HTTPS 和管理端口")
	case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, syscall.Errno(10061)):
		return errors.New("目标端口拒绝连接，请核对设备管理端口和服务是否开启")
	case errors.Is(err, syscall.ENETUNREACH), errors.Is(err, syscall.EHOSTUNREACH),
		errors.Is(err, syscall.Errno(10051)), errors.Is(err, syscall.Errno(10065)):
		return errors.New("目标网络不可达，请核对直连网段、网关与 VLAN")
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &network) && network.Timeout():
		return errors.New("连接设备超时，请核对供电、地址、网线和 VLAN")
	default:
		return errors.New("设备连接中断，请核对网线、管理协议和端口")
	}
}

func Fetch(ctx context.Context, d Device, cr Credentials, method, raw, typ string, body []byte, maxBytes int64) ([]byte, error) {
	read, release, err := BeginRead(ctx, d, cr)
	if err != nil {
		return nil, err
	}
	defer release()
	return read(ctx, method, raw, typ, body, maxBytes)
}

// BeginRead serializes a device's multi-endpoint inspection and reuses its
// first authentication challenge. After a denial, the caller stops the batch.
func BeginRead(ctx context.Context, d Device, cr Credentials) (func(context.Context, string, string, string, []byte, int64) ([]byte, error), func(), error) {
	base, err := d.Endpoint()
	if err != nil {
		return nil, nil, err
	}
	release, err := AcquireLogin(ctx, d.IP)
	if err != nil {
		return nil, nil, err
	}
	a := Auth{}
	var denied error
	return func(ctx context.Context, method, raw, typ string, body []byte, maxBytes int64) ([]byte, error) {
		if denied != nil {
			return nil, denied
		}
		data, err := fetch(ctx, d, cr, base, &a, method, raw, typ, body, maxBytes)
		if AuthenticationFailed(err) {
			denied = err
		}
		return data, err
	}, release, nil
}

func fetch(ctx context.Context, d Device, cr Credentials, base *url.URL, a *Auth, method, raw, typ string, body []byte, maxBytes int64) ([]byte, error) {
	u, e := base.Parse(raw)
	if e != nil || u.Host != base.Host || u.Scheme != base.Scheme || u.User != nil {
		return nil, errors.New("设备返回了另一台机器的地址")
	}
	for attempt := 0; attempt < 2; attempt++ {
		req, e := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(body))
		if e != nil {
			return nil, errors.New("设备请求格式不对")
		}
		if typ != "" {
			req.Header.Set("Content-Type", typ)
		}
		if a.Challenge != "" {
			s, e := a.Header(cr, method, u.RequestURI())
			if e != nil {
				return nil, e
			}
			req.Header.Set("Authorization", s)
		}
		res, e := camHTTP.Do(req)
		if e != nil {
			return nil, ConnectionError(e)
		}
		if LoginHeadersRejected(res.Header.Get) {
			res.Body.Close()
			return nil, Trip(d.IP)
		}
		if res.StatusCode/100 != 2 {
			data, _ := io.ReadAll(io.LimitReader(res.Body, 65536))
			res.Body.Close()
			if LoginRejected(res.StatusCode, data) {
				return nil, Trip(d.IP)
			}
			if res.StatusCode == 401 {
				challenge := res.Header.Get("WWW-Authenticate")
				if attempt == 0 && a.Challenge == "" && cr.User != "" && !authPayload(body) && challenge != "" {
					a.Challenge = challenge
					continue
				}
				return nil, Trip(d.IP)
			}
			return nil, HTTPStatusError{Status: res.StatusCode}
		}
		data, e := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
		res.Body.Close()
		if e != nil || int64(len(data)) > maxBytes {
			return nil, errors.New("设备回复中断或超出大小限制")
		}
		if !strings.HasPrefix(res.Header.Get("Content-Type"), "image/") && !(strings.HasSuffix(u.Path, "/getCameraState") || strings.HasSuffix(u.Path, "/channels/status")) && LoginRejected(res.StatusCode, data) {
			return nil, Trip(d.IP)
		}
		return data, nil
	}
	return nil, errors.New("设备拒绝登录")
}

func esc(v string) string { var b bytes.Buffer; xml.EscapeText(&b, []byte(v)); return b.String() }

const devNS = "http://www.onvif.org/ver10/device/wsdl"
const mediaNS = "http://www.onvif.org/ver10/media/wsdl"

func soap(ctx context.Context, d Device, cr Credentials, path, ns, op, content string) ([]byte, error) {
	var nonce [16]byte
	if _, e := rand.Read(nonce[:]); e != nil {
		return nil, e
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	hash := sha1.New()
	hash.Write(nonce[:])
	hash.Write([]byte(stamp))
	hash.Write([]byte(cr.Password))
	digest := base64.StdEncoding.EncodeToString(hash.Sum(nil))
	sec := `<w:Security xmlns:w="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd" xmlns:u="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd"><w:UsernameToken><w:Username>` + esc(cr.User) + `</w:Username><w:Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">` + digest + `</w:Password><w:Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">` + base64.StdEncoding.EncodeToString(nonce[:]) + `</w:Nonce><u:Created>` + stamp + `</u:Created></w:UsernameToken></w:Security>`
	env := `<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:tt="http://www.onvif.org/ver10/schema"><s:Header>` + sec + `</s:Header><s:Body><` + op + ` xmlns="` + ns + `">` + content + `</` + op + `></s:Body></s:Envelope>`
	data, e := Fetch(ctx, d, cr, "POST", path, `application/soap+xml; charset=utf-8; action="`+ns+"/"+op+`"`, []byte(env), 1<<20)
	if e != nil {
		return nil, e
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	found := false
	for {
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("摄像头 SOAP 回复不完整")
		}
		if s, ok := t.(xml.StartElement); ok {
			if s.Name.Local == "Fault" {
				return nil, fmt.Errorf("设备不接受 %s，请检查权限、时间及型号支持情况", op)
			}
			if s.Name.Local == op+"Response" {
				found = true
			}
		}
	}
	if !found {
		return nil, errors.New("摄像头没有确认这项操作")
	}
	receipt(ctx, op, data)
	return data, nil
}
func first(b []byte, tag, attr string) string {
	d := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := d.Token()
		if e != nil {
			return ""
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == tag {
			if attr == "" {
				var v string
				if d.DecodeElement(&v, &s) == nil {
					return strings.TrimSpace(v)
				}
			}
			for _, a := range s.Attr {
				if a.Name.Local == attr {
					return a.Value
				}
			}
		}
	}
}
func mediaPath(ctx context.Context, d Device, c Credentials) (string, error) {
	b, e := soap(ctx, d, c, "/onvif/device_service", devNS, "GetCapabilities", "<Category>Media</Category>")
	if e != nil {
		return "", e
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := dec.Token()
		if e != nil {
			break
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "Media" {
			var m struct{ XAddr string }
			if dec.DecodeElement(&m, &s) == nil && m.XAddr != "" {
				return m.XAddr, nil
			}
		}
	}
	return "", errors.New("设备未提供 ONVIF 媒体地址")
}
func mediaURI(ctx context.Context, d Device, c Credentials, live, main bool) (string, error) {
	path, e := mediaPath(ctx, d, c)
	if e != nil {
		return "", e
	}
	profile := d.Profile
	if profile == "" || live {
		b, e := soap(ctx, d, c, path, mediaNS, "GetProfiles", "")
		if e != nil {
			return "", e
		}
		type profileInfo struct {
			token string
			size  int
		}
		var ps []profileInfo
		dec := xml.NewDecoder(bytes.NewReader(b))
		for {
			t, e := dec.Token()
			if e != nil {
				break
			}
			s, ok := t.(xml.StartElement)
			if !ok || s.Name.Local != "Profiles" {
				continue
			}
			var p struct {
				Token string `xml:"token,attr"`
				W     int    `xml:"VideoEncoderConfiguration>Resolution>Width"`
				H     int    `xml:"VideoEncoderConfiguration>Resolution>Height"`
			}
			if dec.DecodeElement(&p, &s) == nil && p.Token != "" {
				ps = append(ps, profileInfo{p.Token, p.W * p.H})
			}
		}
		if len(ps) == 0 {
			return "", errors.New("没有可看的 ONVIF 通道")
		}
		pick := ps[0]
		for _, p := range ps {
			if main && p.size > pick.size || !main && p.size > 0 && (pick.size == 0 || p.size < pick.size) {
				pick = p
			}
		}
		profile = pick.token
	}
	op := "GetSnapshotUri"
	setup := ""
	if live {
		op = "GetStreamUri"
		setup = "<StreamSetup><tt:Stream>RTP-Unicast</tt:Stream><tt:Transport><tt:Protocol>RTSP</tt:Protocol></tt:Transport></StreamSetup>"
	}
	b, e := soap(ctx, d, c, path, mediaNS, op, setup+"<ProfileToken>"+esc(profile)+"</ProfileToken>")
	if e != nil {
		return "", e
	}
	uri := first(b, "Uri", "")
	if uri == "" {
		return "", errors.New("设备没有返回画面地址")
	}
	return uri, nil
}
func SnapshotURI(ctx context.Context, d Device, c Credentials) (string, error) {
	return mediaURI(ctx, d, c, false, false)
}

func StreamURI(ctx context.Context, d Device, c Credentials, main bool) (string, error) {
	if _, e := d.Endpoint(); e != nil {
		return "", e
	}
	s := d.SubRTSP
	if main {
		s = d.MainRTSP
	}
	if s != "" {
		return s, nil
	}
	switch strings.ToLower(d.Vendor) {
	case "hikvision":
		ch := "102"
		if main {
			ch = "101"
		}
		return "rtsp://" + d.IP + "/Streaming/Channels/" + ch, nil
	case "dahua":
		st := "1"
		if main {
			st = "0"
		}
		return "rtsp://" + d.IP + "/cam/realmonitor?channel=1&subtype=" + st, nil
	}
	return mediaURI(ctx, d, c, true, main)
}

func cgi(ctx context.Context, d Device, c Credentials, values url.Values) error {
	values.Set("action", "setConfig")
	b, e := Fetch(ctx, d, c, "GET", "/cgi-bin/configManager.cgi?"+values.Encode(), "", nil, 16384)
	if e == nil && strings.TrimSpace(string(b)) != "OK" {
		return errors.New("大华设备没有确认变更")
	}
	if e == nil {
		receipt(ctx, "overlay", nil)
	}
	return e
}
