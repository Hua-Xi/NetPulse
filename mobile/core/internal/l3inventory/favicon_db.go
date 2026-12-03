// SPDX-License-Identifier: GPL-3.0-only
package l3inventory

import (
	"encoding/base64"
	"encoding/binary"
	"math/bits"
	"strings"
)

type fingerprintHint struct{ vendor, kind string }

// Observed Shodan-compatible fingerprints from BishopFox/Favicons,
// data/known_favicons.json, and yoryio/ShodanFavicon (ESXi).
// Product icons can be shared across models.
var faviconHints = map[int32]fingerprintHint{
	999357577: {"海康威视", "摄像机"}, -1830859634: {"海康威视", "可视对讲"},
	2019488876: {"大华", "摄像机"}, 833190513: {"大华", "摄像机"},
	1281253102: {"大华", "录像机"}, 1653394551: {"大华", "摄像机"},
	-1240222446: {"宇视", "监控设备"}, -271448102: {"爱快", "路由器"},
	149371702: {"群晖", "NAS"}, -1395400951: {"华为", "路由器"},
	-884776764: {"华为", "网络设备"}, 1842351293: {"TP-Link", "网络设备"},
	1274078387: {"TP-Link", "网络设备"}, 905744673: {"惠普", "打印机"},
	-2144363468: {"惠普", "打印服务器"}, 45180380: {"VMware", "虚拟化主机"},
}

func faviconHash(raw []byte) int32 {
	encoded := base64.StdEncoding.EncodeToString(raw)
	wrapped := make([]byte, 0, len(encoded)+len(encoded)/76+1)
	for len(encoded) > 0 {
		n := min(76, len(encoded))
		wrapped = append(wrapped, encoded[:n]...)
		wrapped = append(wrapped, '\n')
		encoded = encoded[n:]
	}
	const c1 uint32 = 0xcc9e2d51
	const c2 uint32 = 0x1b873593
	n := len(wrapped)
	var hash uint32
	for len(wrapped) >= 4 {
		word := binary.LittleEndian.Uint32(wrapped)
		hash ^= bits.RotateLeft32(word*c1, 15) * c2
		hash = bits.RotateLeft32(hash, 13)*5 + 0xe6546b64
		wrapped = wrapped[4:]
	}
	var tail uint32
	for i, b := range wrapped {
		tail |= uint32(b) << (8 * i)
	}
	hash ^= bits.RotateLeft32(tail*c1, 15) * c2
	hash ^= uint32(n)
	hash ^= hash >> 16
	hash *= 0x85ebca6b
	hash ^= hash >> 13
	hash *= 0xc2b2ae35
	hash ^= hash >> 16
	return int32(hash)
}

func matchFavicon(raw []byte) fingerprintHint {
	if len(raw) == 0 {
		return fingerprintHint{}
	}
	return faviconHints[faviconHash(raw)]
}

func identifyTLS(text string) fingerprintHint {
	t := strings.ToLower(text)
	for _, item := range []struct{ keyword, vendor, kind string }{
		{"hikvision", "海康威视", "监控设备"}, {"dahua", "大华", "监控设备"},
		{"uniview", "宇视", "监控设备"}, {"synology", "群晖", "NAS"},
		{"vmware", "VMware", "虚拟化主机"}, {"cisco", "思科", "网络设备"},
		{"h3c", "华三", "网络设备"}, {"huawei", "华为", "网络设备"},
		{"fortinet", "Fortinet", "安全网关"}, {"ikuai", "爱快", "路由器"},
		{"openwrt", "OpenWrt", "路由器"}, {"tp-link", "TP-Link", "网络设备"},
		{"mercury", "水星", "网络设备"}, {"hewlett-packard", "惠普", "打印设备"},
		{"canon", "佳能", "打印设备"},
	} {
		if strings.Contains(t, item.keyword) {
			return fingerprintHint{item.vendor, item.kind}
		}
	}
	return fingerprintHint{}
}

func applyIdentityHint(d *Device, h fingerprintHint) {
	if h.vendor == "" {
		return
	}
	if !hasAny(d.Evidence, "SADP", "ONVIF", "L3-ONVIF") || d.Vendor == "" {
		d.Vendor = h.vendor
	}
	if d.Kind == "" || d.Kind == "SMB 文件共享设备" {
		d.Kind = h.kind
	}
}
