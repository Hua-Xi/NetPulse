// Package autoheal evaluates local observations and applies only confirmed, still-current plans.
package autoheal

import (
	"crypto/sha256"
	"fmt"
	"net/netip"
	"strings"
)

type Evidence struct {
	Index          int      `json:"index"`
	AdapterID      string   `json:"adapterId"`
	Adapter        string   `json:"adapter"`
	Exit           string   `json:"exit"`
	Admin          bool     `json:"admin"`
	DHCP           bool     `json:"dhcp"`
	Addresses      []string `json:"addresses"`
	StaticPrefixes []string `json:"staticPrefixes"`
	Gateway        string   `json:"gateway"`
	DNS            []string `json:"dns"`
	Office         bool     `json:"office"`
	BadNeighbor    bool     `json:"badNeighbor"`
	MetricConflict bool     `json:"metricConflict"`
	Proxy          string   `json:"proxy,omitempty"`
	ProxyRefused   bool     `json:"proxyRefused"`
	GatewayTest    string   `json:"gatewayTest"`
	DNSTest        string   `json:"dnsTest"`
	Connectivity   string   `json:"connectivity"`
	FallbackDNS    bool     `json:"fallbackDNS"`
}
type Plan struct {
	ID         string `json:"id"`
	Tool       string `json:"tool"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	NeedsAdmin bool   `json:"needsAdmin"`
	Guarded    bool   `json:"guarded"`
	mode       string
}
type Report struct {
	Evidence Evidence `json:"evidence"`
	Plans    []Plan   `json:"plans"`
}

func Diagnose(e Evidence) Report {
	r := Report{Evidence: e, Plans: []Plan{}}
	if e.Index <= 0 || e.AdapterID == "" {
		return r
	}
	add := func(mode, tool, title, detail string, admin, guard bool) {
		digest := sha256.Sum256([]byte(fmt.Sprintf("%d|%s|%s|%s|%s|%s|%v|%v", e.Index, e.AdapterID, mode, e.Gateway, e.Exit, e.Proxy, e.StaticPrefixes, e.DNS)))
		r.Plans = append(r.Plans, Plan{fmt.Sprintf("%x", digest[:12]), tool, title, detail, admin, guard, mode})
	}
	hasIPv4, usable := false, false
	for _, v := range e.Addresses {
		ip, err := netip.ParseAddr(v)
		if err == nil && ip.Is4() {
			hasIPv4 = true
			if !ip.IsLinkLocalUnicast() && !ip.IsUnspecified() {
				usable = true
			}
		}
	}
	if e.DHCP && (!hasIPv4 || !usable) {
		add("renewDHCP", "heal_renew_dhcp", "重新申请 IP", "这张网卡没有拿到可用的 IPv4 地址。向 DHCP 服务器重新申请租约。", true, true)
	}
	gw, _ := netip.ParseAddr(e.Gateway)
	if !e.DHCP && gw.Is4() && len(e.StaticPrefixes) > 0 {
		match := false
		for _, v := range e.StaticPrefixes {
			p, err := netip.ParsePrefix(v)
			if err == nil && p.Contains(gw) {
				match = true
			}
		}
		if !match {
			add("dhcp", "heal_apply_nic_guarded", "切回自动获取 IP", "静态地址与本机配置的网关不在同一网段。切回 DHCP，改前备份。", true, true)
			if e.Office {
				add("office", "heal_apply_nic_guarded", "恢复办公网", "恢复为这张网卡保存的办公网 IP、网关及 DNS。", true, true)
			}
		}
	}
	if e.ProxyRefused && e.Proxy != "" {
		add("proxy", "heal_disable_stale_proxy", "关闭残留的系统代理", "本机代理 "+e.Proxy+" 已拒绝连接。关闭手动代理开关，保留原地址供撤销。", false, false)
	}
	if e.DNSTest == "fail" && (e.FallbackDNS || e.Connectivity == "ok") {
		add("flushDNS", "heal_flush_dns", "刷新 DNS 缓存", "本机 DNS 查询失败。清除缓存后重新解析。", true, false)
		if e.FallbackDNS {
			add("repairDNS", "heal_switch_dns", "临时换用备用 DNS", "本机 DNS 查询失败，备用 DNS 能解析。IPv4 DNS 将设为 223.5.5.5 和 119.29.29.29。", true, true)
		}
	}
	if e.MetricConflict {
		add("metric", "heal_set_metric", "优先走这张网卡", "当前出口为 "+e.Exit+"，把 "+e.Adapter+" 的 IPv4 接口跃点数调为 1。", true, true)
	}
	if e.BadNeighbor && e.GatewayTest == "fail" {
		add("clearARP", "heal_clear_arp", "清理失效的 ARP 记录", "网关没有响应，邻居表也未解析出网关。清理本接口失效项后复测。", true, false)
	}
	return r
}
func verifyText(before, after Evidence) string {
	describe := func(s string) string {
		switch s {
		case "ok":
			return "通"
		case "fail":
			return "失败"
		}
		return "未测到"
	}
	changes := []string{"网关 " + describe(before.GatewayTest) + " → " + describe(after.GatewayTest), "DNS " + describe(before.DNSTest) + " → " + describe(after.DNSTest), "外网 TCP " + describe(before.Connectivity) + " → " + describe(after.Connectivity)}
	return strings.Join(changes, "；")
}
