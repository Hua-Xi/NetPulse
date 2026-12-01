package cctvprov

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// vendorReader negotiates authentication on a read-only resource before sending
// any management command. Keep the login gate held until the caller is done.
type vendorReader struct {
	base *url.URL
	ip   string
	auth Auth
	cred Credentials
}

func openVendor(ctx context.Context, d Device, cr Credentials, readPath string) (*vendorReader, func(), error) {
	base, err := d.Endpoint()
	if err != nil {
		return nil, nil, err
	}
	if cr.User == "" || cr.Password == "" {
		return nil, nil, errors.New("请填入管理员账号和原密码，或选择已有凭据的设备")
	}
	release, err := AcquireLogin(ctx, d.IP)
	if err != nil {
		return nil, nil, err
	}
	s := &vendorReader{base: base, ip: d.IP, cred: cr}
	res, err := s.request(ctx, readPath, false)
	if err != nil {
		release()
		return nil, nil, err
	}
	defer res.Body.Close()
	b, readErr := io.ReadAll(io.LimitReader(res.Body, 65537))
	challenge := res.Header.Get("WWW-Authenticate")
	switch {
	case readErr != nil:
		err = errors.New("设备的登录回复中断")
	case LoginHeadersRejected(res.Header.Get) || LoginRejected(res.StatusCode, b):
		err = Trip(d.IP)
	case res.StatusCode != 401 || challenge == "":
		err = errors.New("设备未提供此管理接口的登录验证，请使用厂商工具")
	case !strings.HasPrefix(strings.ToLower(challenge), "digest ") && !(base.Scheme == "https" && strings.HasPrefix(strings.ToLower(challenge), "basic ")):
		err = errors.New("此登录方式需要受信任的 HTTPS 或设备 Digest 认证")
	}
	if err != nil {
		release()
		return nil, nil, err
	}
	s.auth.Challenge = challenge
	return s, release, nil
}

func (s *vendorReader) request(ctx context.Context, path string, authenticated bool) (*http.Response, error) {
	u, err := s.base.Parse(path)
	if err != nil || u.Host != s.base.Host || u.Scheme != s.base.Scheme || u.User != nil {
		return nil, errors.New("设备接口地址不正确")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Close = true
	if authenticated {
		header, e := s.auth.Header(s.cred, req.Method, u.RequestURI())
		if e != nil {
			return nil, e
		}
		req.Header.Set("Authorization", header)
	}
	res, err := camHTTP.Do(req)
	if err != nil {
		return nil, errors.New("管理接口没有回复，请核对设备地址、网卡和证书")
	}
	return res, nil
}

func (s *vendorReader) get(ctx context.Context, path string) ([]byte, error) {
	res, err := s.request(ctx, path, true)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if res.StatusCode == 401 || LoginHeadersRejected(res.Header.Get) || LoginRejected(res.StatusCode, b) {
		return nil, Trip(s.ip)
	}
	if err != nil || len(b) > 65536 {
		return nil, errors.New("管理接口回包不完整或过大")
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("设备返回 HTTP %d，请检查型号、权限和接口支持情况", res.StatusCode)
	}
	return b, nil
}

const recoveryCap = "/ISAPI/Security/capabilities"
const recoveryQR = "/ISAPI/Security/email/qrCode?format=json"

func RecoveryQR(ctx context.Context, d Device, cr Credentials) (string, error) {
	s, done, e := openVendor(ctx, d, cr, recoveryCap)
	if e != nil {
		return "", e
	}
	defer done()
	b, e := s.get(ctx, recoveryCap)
	if e != nil {
		return "", e
	}
	var cap struct {
		Supported bool `xml:"isSupportSecurityEmail"`
	}
	if xml.Unmarshal(b, &cap) != nil || !cap.Supported {
		return "", errors.New("此设备未开放找回邮箱二维码，请在 SADP 的忘记密码页选择官方 XML 流程")
	}
	b, e = s.get(ctx, recoveryQR)
	if e != nil {
		return "", e
	}
	var reply struct {
		SecurityEmailQrCode struct{ SecurityInformation []struct{ QRCode string } }
	}
	if json.Unmarshal(b, &reply) != nil || len(reply.SecurityEmailQrCode.SecurityInformation) != 1 {
		return "", errors.New("设备未给出唯一的找回二维码，请在 SADP 中选择恢复方式")
	}
	code := reply.SecurityEmailQrCode.SecurityInformation[0].QRCode
	if len(code) == 0 || len(code) > 1024 || strings.IndexFunc(code, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return "", errors.New("二维码内容为空或格式暂未收录，请走官方 XML 流程")
	}
	return code, nil
}

const dahuaNetwork = "/cgi-bin/configManager.cgi?action=getConfig&name=Network"

var dahuaNIC = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

func dahuaSetNetwork(ctx context.Context, d Device, cr Credentials, c Change) error {
	s, done, e := openVendor(ctx, d, cr, dahuaNetwork)
	if e != nil {
		return e
	}
	defer done()
	b, e := s.get(ctx, dahuaNetwork)
	if e != nil {
		return e
	}
	fields := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.HasPrefix(k, "table.Network.") {
			if _, dup := fields[k]; dup {
				return errors.New("配置回包有重复字段，请在 ConfigTool 核对网口")
			}
			fields[k] = v
		}
	}
	matches := 0
	var prefix string
	want, e := net.ParseMAC(d.MAC)
	if e != nil || len(want) != 6 {
		return errors.New("请选择带 MAC 的大华发现记录")
	}
	for k, v := range fields {
		if !strings.HasSuffix(k, ".PhysicalAddress") {
			continue
		}
		m, err := net.ParseMAC(v)
		p := strings.TrimSuffix(k, ".PhysicalAddress")
		if err == nil && m.String() == want.String() && fields[p+".IPAddress"] == d.IP && dahuaNIC.MatchString(strings.TrimPrefix(p, "table.Network.")) {
			matches++
			prefix = strings.TrimPrefix(p, "table.") + "."
		}
	}
	if matches != 1 {
		return errors.New("设备网口表和所选 IP、MAC 对不上，已停止改地址")
	}
	values := url.Values{"action": {"setConfig"}}
	if c.UseDHCP {
		values.Set(prefix+"DhcpEnable", "true")
	} else {
		values.Set(prefix+"DhcpEnable", "false")
		values.Set(prefix+"IPAddress", c.StartIP)
		values.Set(prefix+"SubnetMask", c.Mask)
		if c.Gateway != "" {
			values.Set(prefix+"DefaultGateway", c.Gateway)
		}
		if c.DNS != "" {
			values.Set(prefix+"DnsServers[0]", c.DNS)
		}
	}
	b, e = s.get(ctx, "/cgi-bin/configManager.cgi?"+values.Encode())
	if e != nil {
		return fmt.Errorf("%w；请重新发现设备核对地址后再决定是否继续", e)
	}
	if strings.TrimSpace(string(b)) != "OK" {
		return errors.New("没有收到大华 OK 回执，请重新发现设备核对地址")
	}
	return nil
}
