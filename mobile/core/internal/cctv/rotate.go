package cctv

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Extract an unchanged element subtree together with all inherited namespaces.
// Firmware may include vendor extensions or QName attributes that cannot be
// correctly re-encoded by rebuilding the configuration from selected fields.
func configuration(b []byte) ([]byte, error) {
	d := xml.NewDecoder(bytes.NewReader(b))
	scopes := []map[string]string{{}}
	start, tagEnd, depth := -1, 0, 0
	extra := ""
	for {
		begin := int(d.InputOffset())
		t, e := d.RawToken()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("无效 ONVIF 配置")
		}
		switch v := t.(type) {
		case xml.StartElement:
			if len(scopes) > 64 {
				return nil, errors.New("视频源配置嵌套过深")
			}
			m := map[string]string{}
			for k, val := range scopes[len(scopes)-1] {
				m[k] = val
			}
			own := map[string]bool{}
			for _, a := range v.Attr {
				k := ""
				if a.Name.Space == "xmlns" {
					k = "xmlns:" + a.Name.Local
				} else if a.Name.Space == "" && a.Name.Local == "xmlns" {
					k = "xmlns"
				}
				if k != "" {
					m[k] = a.Value
					own[k] = true
				}
			}
			scopes = append(scopes, m)
			if start < 0 && v.Name.Local == "Configuration" {
				start, tagEnd, depth = begin, int(d.InputOffset()), len(scopes)
				keys := []string{}
				for k := range m {
					if !own[k] {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					extra += " " + k + "=\"" + escape(m[k]) + "\""
				}
			}
		case xml.EndElement:
			if start >= 0 && len(scopes) == depth {
				out := append([]byte(nil), b[start:tagEnd-1]...)
				out = append(out, extra...)
				out = append(out, b[tagEnd-1:d.InputOffset()]...)
				return out, nil
			}
			scopes = scopes[:len(scopes)-1]
		}
	}
	return nil, errors.New("设备缺少视频源配置")
}
func modify(b []byte, parent, field, value string) ([]byte, error) {
	_, a, z, e := xmlValue(b, parent, field)
	if e != nil {
		return nil, e
	}
	if a == z && a >= 2 && string(b[a-2:a]) == "/>" {
		start := bytes.LastIndexByte(b[:a], '<')
		if start < 0 {
			return nil, errors.New("设备 XML 无效")
		}
		name := strings.Fields(string(b[start+1 : a-2]))
		if len(name) == 0 {
			return nil, errors.New("设备 XML 标签为空")
		}
		out := append([]byte(nil), b[:a-2]...)
		out = append(out, ">"+escape(value)+"</"+name[0]+">"...)
		return append(out, b[z:]...), nil
	}
	out := append([]byte(nil), b[:a]...)
	out = append(out, escape(value)...)
	return append(out, b[z:]...), nil
}
func (c *camera) rotateONVIF(ctx context.Context, media, token string) error {
	if token == "" {
		return errors.New("未找到视频源配置编号")
	}
	resp, e := c.soap(ctx, media, mediaNS, "GetVideoSourceConfiguration", "<m:ConfigurationToken>"+escape(token)+"</m:ConfigurationToken>")
	if e != nil {
		return e
	}
	cfg, e := configuration(resp)
	if e != nil {
		return e
	}
	mode, _, _, e := xmlValue(cfg, "Rotate", "Mode")
	if e != nil {
		return errors.New("当前视频源未提供旋转配置")
	}
	degree, _, _, e := xmlValue(cfg, "Rotate", "Degree")
	if e != nil {
		return errors.New("设备未提供可调旋转角度")
	}
	angle, e := strconv.Atoi(strings.TrimSpace(degree))
	if e != nil || angle < 0 || angle >= 360 {
		return errors.New("设备旋转角度无效")
	}
	if mode == "OFF" {
		angle = 0
	} else if mode != "ON" {
		return errors.New("设备处于自动旋转模式，无法切换角度")
	}
	angle = (angle + 180) % 360
	mode = "ON"
	if angle == 0 {
		mode = "OFF"
	}
	cfg, e = modify(cfg, "Rotate", "Mode", mode)
	if e != nil {
		return e
	}
	cfg, e = modify(cfg, "Rotate", "Degree", strconv.Itoa(angle))
	if e != nil {
		return e
	}
	_, e = c.soap(ctx, media, mediaNS, "SetVideoSourceConfiguration", string(cfg)+"<m:ForcePersistence>true</m:ForcePersistence>")
	return e
}
