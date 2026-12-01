package playbook

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
)

var hostname = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)

func safeURL(raw string, schemes ...string) bool {
	u, e := url.Parse(raw)
	if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || len(raw) > 2048 {
		return false
	}
	for _, s := range schemes {
		if u.Scheme == s {
			return true
		}
	}
	return false
}
func (n Node) ValidateCard() error {
	if n.Type != "choice" && n.Instructions != "" || len([]rune(n.Instructions)) > 1000 || n.Type != "ending" && n.AIHandoff {
		return errors.New("卡片说明或会诊设置不合适")
	}
	if n.Type != "probe" {
		if n.Params != nil {
			return errors.New("只有自动检查能设参数")
		}
		return nil
	}
	if !allowedActions[n.Action] {
		return errors.New("未登记的检查工具")
	}
	p := n.Params
	if p == nil {
		return nil
	}
	if p.TimeoutSec < 0 || p.TimeoutSec > 30 || p.Port < 0 || p.Port > 65535 || p.Size < 0 || p.Size > 9000 || p.ExpectStatus != 0 && (p.ExpectStatus < 100 || p.ExpectStatus > 599) || len([]rune(p.Note)) > 500 {
		return errors.New("检查秒数、端口、包长、状态码或备注超出范围")
	}
	if p.Match != "" {
		if n.Action != "http_check" || len(p.Match) > 256 {
			return errors.New("正文匹配规则只用于网页检查，最长 256 字节")
		}
		if _, err := regexp.Compile(p.Match); err != nil {
			return errors.New("正文匹配表达式无效")
		}
	}
	if p.URL != "" {
		good := n.Action == "cctv_check" && safeURL(p.URL, "rtsp") || n.Action == "http_check" && safeURL(p.URL, "http", "https")
		if !good {
			return errors.New("请填写该检查使用的网址，勿含账号和密码")
		}
	}
	if p.DNS != "" {
		if n.Action != "dns_race" || net.ParseIP(p.DNS) == nil && !safeURL(p.DNS, "https") {
			return errors.New("解析器请填 IP 或 HTTPS DoH 地址")
		}
	}
	if p.Target != "" {
		parts := []string{p.Target}
		if n.Action == "ghost_sample" {
			parts = strings.FieldsFunc(p.Target, func(r rune) bool { return r == ',' || r == ' ' || r == '，' })
			if len(parts) == 0 || len(parts) > 4 {
				return errors.New("请选择 1–4 个采样地址")
			}
		}
		for _, v := range parts {
			if n.Action == "scan" && strings.Contains(v, "/") {
				sub, e := netip.ParsePrefix(v)
				if e != nil || !sub.Addr().Is4() || sub.Bits() < 24 || !sub.Addr().IsPrivate() {
					return errors.New("网段只支持内网 /24 到 /32")
				}
				continue
			}
			if a, e := netip.ParseAddr(v); e == nil && !a.IsUnspecified() && !a.IsMulticast() {
				continue
			}
			if n.Action == "mactrace" {
				if _, e := net.ParseMAC(v); e == nil {
					continue
				}
			}
			if net.ParseIP(v) != nil || !hostname.MatchString(v) {
				return errors.New("目标请填设备 IP 或域名")
			}
		}
	}
	return nil
}
