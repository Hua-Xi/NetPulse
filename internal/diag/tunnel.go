package diag

import (
	"net/netip"
	"netpulse/internal/envcheck"
	"strings"
)

var tunRange = netip.MustParsePrefix("198.18.0.0/15")

func TunnelHint(adapters []envcheck.Adapter, firstHop string) string {
	observed, err := netip.ParseAddr(firstHop)
	if err != nil {
		return ""
	}
	for _, nic := range adapters {
		if !nic.Up {
			continue
		}
		name := strings.ToLower(nic.Name)
		for _, v := range nic.Addresses {
			ip, _, _ := strings.Cut(v, "/")
			a, err := netip.ParseAddr(ip)
			if err != nil {
				continue
			}
			tun := tunRange.Contains(a) || strings.Contains(name, "tun") || strings.Contains(name, "wintun")
			if tun && (a == observed || tunRange.Contains(a) && tunRange.Contains(observed)) {
				return "首跳 TTL=1 的响应与本机 TUN 虚拟接口地址吻合，可能在本机被代理接管。请在高级参数中指定有线或 Wi-Fi 物理网卡的源 IP，再比较路径。"
			}
		}
	}
	return ""
}
