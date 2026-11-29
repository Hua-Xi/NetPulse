package cctvprov

import (
	"errors"
	"net"
	"net/netip"
)

type NetworkAssist struct {
	CrossSubnet bool   `json:"crossSubnet"`
	Inactive    bool   `json:"inactive"`
	Target      string `json:"target"`
	Mask        string `json:"mask"`
	NeedsAlias  bool   `json:"needsAlias"`
	RemoveAfter bool   `json:"removeAfter"`
	Detail      string `json:"detail"`
}

func AuxiliaryPlan(deviceIP, mask string, localPrefixes []string, inactive bool) (NetworkAssist, error) {
	r := NetworkAssist{Target: deviceIP, Mask: mask, Inactive: inactive}
	ip, e := netip.ParseAddr(deviceIP)
	if e != nil || !ip.Is4() || ip.IsLoopback() || ip.IsMulticast() || ip.IsUnspecified() {
		return r, errors.New("请填写有效的设备 IPv4")
	}
	seen, match := false, false
	for _, p := range localPrefixes {
		n, e := netip.ParsePrefix(p)
		if e == nil && n.Addr().Is4() && !n.Addr().IsLoopback() {
			seen = true
			match = match || n.Contains(ip)
		}
	}
	r.CrossSubnet = seen && !match
	r.NeedsAlias = r.CrossSubnet && mask != ""
	if r.NeedsAlias {
		bits, _ := net.IPMask(net.ParseIP(mask).To4()).Size()
		if bits < 1 || bits > 30 {
			return r, errors.New("请核对摄像头的子网掩码")
		}
		r.RemoveAfter = true
		r.Detail = "在选定网卡上探测空闲地址后临时加 IP，改完撤销这一个辅助地址。"
	}
	if inactive {
		r.Detail += "先用厂商官方工具激活。"
	}
	return r, nil
}
