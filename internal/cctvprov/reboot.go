package cctvprov

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// A disruptive vendor request is sent only once. Negotiate its HTTP challenge
// on a read-only resource first, so an unprotected endpoint is never rebooted.
var rebootHTTP = &http.Client{Timeout: 8 * time.Second, Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32768}, CheckRedirect: camHTTP.CheckRedirect}

func rebootDevice(ctx context.Context, d Device, cr Credentials) error {
	probe, method, path := "", "", ""
	switch strings.ToLower(d.Vendor) {
	case "hikvision":
		probe, method, path = "/ISAPI/System/deviceInfo", http.MethodPut, "/ISAPI/System/reboot"
	case "dahua":
		probe, method, path = "/cgi-bin/magicBox.cgi?action=getSystemInfo", http.MethodGet, "/cgi-bin/magicBox.cgi?action=reboot"
	default:
		_, err := soap(ctx, d, cr, "/onvif/device_service", devNS, "SystemReboot", "")
		return err
	}
	base, err := d.Endpoint()
	if err != nil {
		return err
	}
	release, err := AcquireLogin(ctx, d.IP)
	if err != nil {
		return err
	}
	defer release()
	request := func(method, path, auth string) (int, http.Header, []byte, error) {
		u, err := base.Parse(path)
		if err != nil {
			return 0, nil, nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
		if err != nil {
			return 0, nil, nil, err
		}
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := rebootHTTP.Do(req)
		if err != nil {
			return 0, nil, nil, errors.New("未收到设备确认。请查看设备在线状态后再决定是否重试")
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, 65537))
		if err != nil || len(data) > 65536 {
			return 0, nil, nil, errors.New("设备回复不完整")
		}
		if LoginHeadersRejected(resp.Header.Get) || LoginRejected(resp.StatusCode, data) {
			return 0, nil, nil, Trip(d.IP)
		}
		return resp.StatusCode, resp.Header, data, nil
	}
	status, headers, _, err := request(http.MethodGet, probe, "")
	if err != nil {
		return err
	}
	if status != 401 || headers.Get("WWW-Authenticate") == "" {
		return errors.New("设备没有在只读接口提供登录挑战，请核对所选厂商和管理地址")
	}
	challenge := Auth{Challenge: headers.Get("WWW-Authenticate")}
	auth, err := challenge.Header(cr, method, path)
	if err != nil {
		return err
	}
	status, _, data, err := request(method, path, auth)
	if err != nil {
		return err
	}
	if status == 401 {
		return Trip(d.IP)
	}
	if status/100 != 2 {
		return errors.New("设备拒绝重启，请检查账号权限和设备接口")
	}
	if method == http.MethodPut {
		var v struct {
			XMLName xml.Name `xml:"ResponseStatus"`
			Code    int      `xml:"statusCode"`
		}
		if xml.Unmarshal(data, &v) != nil || v.Code != 1 {
			return errors.New("设备未返回成功的重启回执，请检查在线状态")
		}
	} else if strings.TrimSpace(string(data)) != "OK" {
		return errors.New("设备未返回成功的重启回执，请检查在线状态")
	}
	receipt(ctx, "SystemReboot", nil)
	return nil
}
