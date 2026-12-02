package cctv

import (
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var rebootHTTP = &http.Client{
	Timeout:       8 * time.Second,
	Transport:     &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32768},
	CheckRedirect: httpClient.CheckRedirect,
}

func (s *Service) reboot(ctx context.Context, devices []Device) (any, error) {
	cameras := make([]*camera, 0, len(devices))
	seen := map[string]bool{}
	for _, d := range devices {
		c, err := d.open(s.allowLocal)
		if err != nil {
			return nil, err
		}
		if c.User == "" || c.Password == "" {
			return nil, errors.New("请先填写所有设备的管理账号和密码")
		}
		if host := c.origin.Hostname(); !seen[host] {
			seen[host] = true
			cameras = append(cameras, c)
		}
	}
	results := make([]result, 0, len(cameras))
	for _, c := range cameras {
		row := result{Target: c.origin.Host, Field: "reboot"}
		release, err := c.enter(ctx)
		if err == nil {
			err = c.reboot(ctx)
			release()
		}
		row.OK = err == nil
		if err != nil {
			row.Error = err.Error()
		}
		results = append(results, row)
	}
	return map[string]any{"results": results}, nil
}

func (c *camera) reboot(ctx context.Context) error {
	var probe, method, action string
	switch c.Vendor {
	case "hikvision":
		probe, method, action = "/ISAPI/System/deviceInfo", http.MethodPut, "/ISAPI/System/reboot"
	case "dahua":
		probe, method, action = "/cgi-bin/magicBox.cgi?action=getSystemInfo", http.MethodGet, "/cgi-bin/magicBox.cgi?action=reboot"
	default:
		_, err := c.soap(ctx, "/onvif/device_service", devNS, "SystemReboot", "")
		return err
	}
	send := func(method, path, challenge string) (int, http.Header, []byte, error) {
		rel, err := url.Parse(path)
		if err != nil {
			return 0, nil, nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, c.origin.ResolveReference(rel).String(), nil)
		if err != nil {
			return 0, nil, nil, err
		}
		if challenge != "" {
			if err := auth(challenge, req, c.User, c.Password); err != nil {
				return 0, nil, nil, err
			}
		}
		res, err := rebootHTTP.Do(req)
		if err != nil {
			return 0, nil, nil, errors.New("未收到设备确认，请先查看设备在线状态")
		}
		defer res.Body.Close()
		b, err := io.ReadAll(io.LimitReader(res.Body, 65537))
		if err != nil || len(b) > 65536 {
			return 0, nil, nil, errors.New("设备回执不完整")
		}
		if res.StatusCode == 423 || authRejected(b) || (challenge != "" && res.StatusCode == 401) {
			return 0, nil, nil, c.reject()
		}
		return res.StatusCode, res.Header, b, nil
	}
	status, h, _, err := send(http.MethodGet, probe, "")
	if err != nil {
		return err
	}
	challenge := h.Get("WWW-Authenticate")
	for _, v := range h.Values("WWW-Authenticate") {
		if strings.HasPrefix(strings.ToLower(v), "digest ") {
			challenge = v
			break
		}
	}
	if status != 401 || challenge == "" {
		return errors.New("只读接口未提供登录挑战，请核对厂商和管理地址")
	}
	status, _, data, err := send(method, action, challenge)
	if err != nil {
		return err
	}
	if status/100 != 2 {
		return errors.New("设备拒绝重启，请核对管理权限")
	}
	if method == http.MethodPut {
		var v struct {
			XMLName xml.Name `xml:"ResponseStatus"`
			Code    int      `xml:"statusCode"`
		}
		if xml.Unmarshal(data, &v) == nil && v.Code == 1 {
			return nil
		}
	} else if strings.TrimSpace(string(data)) == "OK" {
		return nil
	}
	return errors.New("设备未返回成功的重启回执，请检查在线状态")
}
