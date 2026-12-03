package cctv

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

// xmlValue returns byte offsets so unrelated firmware-specific configuration survives a PUT.
func xmlValue(b []byte, parent, name string) (string, int, int, error) {
	dec := xml.NewDecoder(bytes.NewReader(b))
	stack := []string{}
	start := -1
	for {
		before := int(dec.InputOffset())
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", 0, 0, errors.New("设备配置 XML 无效")
		}
		switch v := t.(type) {
		case xml.StartElement:
			if start >= 0 {
				return "", 0, 0, errors.New("设备配置项格式不兼容")
			}
			if len(stack) > 0 && strings.EqualFold(stack[len(stack)-1], parent) && strings.EqualFold(v.Name.Local, name) {
				start = int(dec.InputOffset())
			}
			stack = append(stack, v.Name.Local)
		case xml.EndElement:
			if start >= 0 {
				var value string
				if e := xml.Unmarshal(append(append([]byte("<v>"), b[start:before]...), []byte("</v>")...), &value); e != nil {
					return "", 0, 0, e
				}
				return value, start, before, nil
			}
			stack = stack[:len(stack)-1]
		}
	}
	return "", 0, 0, errors.New("设备未提供此配置项")
}

const hikIPAddressPath = "/ISAPI/System/Network/interfaces/1/ipAddress"

func addressEdit(field string) bool { return field == "ip" || field == "dhcp" }

func (c *camera) setXML(ctx context.Context, path string, b []byte, parent, name, value string) error {
	out, e := modify(b, parent, name, value)
	if e != nil {
		return e
	}
	resp, e := c.request(ctx, "PUT", path, "application/xml", out, 1<<20)
	if e != nil {
		if path == hikIPAddressPath && (errors.Is(e, errCameraConnection) || errors.Is(e, errCameraResponse)) {
			return errors.New("结果待核对：设备未返回完整改参回执，请重新发现设备")
		}
		return e
	}
	var s struct {
		Code string `xml:"statusCode"`
	}
	if xml.Unmarshal(resp, &s) != nil || s.Code == "" {
		if path == hikIPAddressPath {
			return errors.New("结果待核对：设备未返回明确的改参回执，请重新发现设备")
		}
		return errors.New("设备没有确认配置写入")
	}
	if s.Code != "1" && !(path == hikIPAddressPath && s.Code == "7") {
		return errors.New("设备拒绝配置写入")
	}
	return nil
}
func (c *camera) dahuaConfig(ctx context.Context, group string) (map[string]string, error) {
	b, e := c.request(ctx, "GET", "/cgi-bin/configManager.cgi?action=getConfig&name="+url.QueryEscape(group), "", nil, 1<<20)
	if e != nil {
		return nil, e
	}
	m := map[string]string{}
	for _, line := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(strings.TrimSuffix(line, "\r"), "=")
		if ok && strings.HasPrefix(k, "table.") {
			m[strings.TrimPrefix(k, "table.")] = v
		}
	}
	return m, nil
}
func (c *camera) setDahua(ctx context.Context, v url.Values) error {
	v.Set("action", "setConfig")
	b, e := c.request(ctx, "GET", "/cgi-bin/configManager.cgi?"+v.Encode(), "", nil, 1<<20)
	if e != nil {
		return e
	}
	if strings.TrimSpace(string(b)) != "OK" {
		return errors.New("设备没有确认配置写入")
	}
	return nil
}

type configEntry struct {
	before string
	write  func(context.Context, string) error
}

func (c *camera) config(ctx context.Context, field string) (configEntry, error) {
	var ent configEntry
	switch c.Vendor {
	case "hikvision":
		var path, parent, name string
		switch field {
		case "name":
			path, parent, name = "/ISAPI/System/deviceInfo", "DeviceInfo", "deviceName"
		case "osd":
			path, parent, name = fmt.Sprintf("/ISAPI/System/Video/inputs/channels/%d/overlays/channelNameOverlay", c.Channel), "ChannelNameOverlay", "name"
		case "ip":
			path, parent, name = hikIPAddressPath, "IPAddress", "ipAddress"
		case "dhcp":
			path, parent, name = hikIPAddressPath, "IPAddress", "addressingType"
		default:
			return ent, errors.New("未知配置项")
		}
		b, e := c.request(ctx, "GET", path, "", nil, 1<<20)
		if field == "osd" {
			var code httpFailure
			fallback := errors.As(e, &code) && (code == 404 || code == 405 || code == 501)
			if e == nil {
				_, _, _, missing := xmlValue(b, parent, name)
				fallback = missing != nil
			}
			// Some models keep the displayed text in VideoInputChannel.name; the
			// overlay endpoint then exposes only coordinates and visibility.
			if fallback {
				path = fmt.Sprintf("/ISAPI/System/Video/inputs/channels/%d", c.Channel)
				parent = "VideoInputChannel"
				name = "name"
				b, e = c.request(ctx, "GET", path, "", nil, 1<<20)
			}
		}
		if e != nil {
			return ent, e
		}
		if field == "ip" {
			mode, _, _, e := xmlValue(b, parent, "addressingType")
			if e != nil || !strings.EqualFold(mode, "static") {
				return ent, errors.New("仅支持修改已配置静态地址的设备")
			}
		}
		val, _, _, e := xmlValue(b, parent, name)
		if e != nil {
			return ent, e
		}
		ent.before = val
		ent.write = func(ctx context.Context, s string) error {
			if field == "dhcp" && s == "static" {
				ip, _, _, _ := xmlValue(b, "IPAddress", "ipAddress")
				mask, _, _, _ := xmlValue(b, "IPAddress", "subnetMask")
				if net.ParseIP(ip).To4() == nil || ip == "0.0.0.0" || net.ParseIP(mask).To4() == nil || mask == "0.0.0.0" {
					return errors.New("设备未报告可保留的 IPv4 和掩码，请从设备管理页设置固定地址")
				}
			}
			return c.setXML(ctx, path, b, parent, name, s)
		}
	case "dahua":
		var g, k string
		switch field {
		case "name":
			g, k = "General", "General.MachineName"
		case "osd":
			g, k = "ChannelTitle", fmt.Sprintf("ChannelTitle[%d].Name", c.Channel-1)
		case "ip":
			g, k = "Network", "Network.eth0.IPAddress"
		default:
			return ent, errors.New("未知配置项")
		}
		m, e := c.dahuaConfig(ctx, g)
		if e != nil {
			return ent, e
		}
		if field == "ip" && !strings.EqualFold(m["Network.eth0.DhcpEnable"], "false") {
			return ent, errors.New("仅支持修改已配置静态地址的设备")
		}
		val, ok := m[k]
		if !ok {
			return ent, errors.New("设备缺少此配置项")
		}
		ent.before = val
		ent.write = func(ctx context.Context, s string) error { return c.setDahua(ctx, url.Values{k: {s}}) }
	default:
		return ent, errors.New("批量写入支持海康 ISAPI 与大华 CGI")
	}
	return ent, nil
}
func validateValue(field, value string) error {
	if field == "dhcp" {
		if value != "dynamic" && value != "static" {
			return errors.New("请选择自动获取地址或固定地址")
		}
		return nil
	}
	if field == "ip" {
		ip, e := netip.ParseAddr(value)
		if e != nil || !ip.Is4() || !(ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
			return errors.New("新地址须为局域网 IPv4 地址")
		}
		return nil
	}
	if field != "name" && field != "osd" {
		return errors.New("未知配置项")
	}
	if strings.TrimSpace(value) == "" || len([]rune(value)) > 64 || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return errors.New("名称须为 1 至 64 个可显示字符")
	}
	return nil
}
