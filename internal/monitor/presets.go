package monitor

import (
	"errors"
	"net"
	"sort"

	"netpulse/internal/netcard"
)

// RoutePreference follows Windows' sum of interface metric and route metric.
func Office(inv netcard.Inventory, destination, publicDNS string) (Workspace, error) {
	gateway, nic, err := DefaultGateway(inv)
	if err != nil {
		return Workspace{}, err
	}
	var dns string
	for _, server := range nic.DNS {
		if net.ParseIP(server).To4() != nil {
			dns = server
			break
		}
	}
	if dns == "" {
		return Workspace{}, errors.New("默认出口网卡没有可用的 IPv4 DNS，请手动设置监控目标")
	}
	if publicDNS == "" {
		publicDNS = "1.1.1.1"
	}
	if dns == publicDNS {
		return Workspace{}, errors.New("公网 DNS 与出口网卡 DNS 相同，请另选公网 DNS 以作对照")
	}
	w := Workspace{Name: "上网 / 办公卡顿专查", Payload: 64, Targets: []Target{
		{IP: gateway, Name: "默认网关", Group: "本机出口", Protocol: "icmp", Role: "gateway"},
		{IP: dns, Name: "出口网卡 DNS", Group: "DNS", Protocol: "dns", Role: "lan-dns"},
		{IP: publicDNS, Name: "公网 DNS", Group: "DNS", Protocol: "dns", Role: "wan-dns"},
		{IP: destination, Name: "指定目标", Group: "业务目标", Protocol: "icmp", Role: "destination"},
	}}
	// Monitoring the gateway itself as the destination is redundant and ambiguous.
	return w.Normalize()
}
func Camera(ip string, port int) (Workspace, error) {
	if port == 0 {
		port = 554
	}
	if port != 554 && port != 80 && port != 8000 && port != 37777 {
		return Workspace{}, errors.New("摄像头端口请选择 554、80、8000 或 37777")
	}
	w := Workspace{Name: "监控摄像头 / 视频流卡顿专查", Payload: 1400, Burst: 4, Camera: true, Targets: []Target{{IP: ip, Name: "摄像头", Group: "视频链路", Protocol: "tcp", Port: port}}}
	return w.Normalize()
}

func DefaultGateway(inv netcard.Inventory) (string, netcard.Adapter, error) {
	choices := append([]netcard.Route(nil), inv.Routes...)
	sort.SliceStable(choices, func(i, j int) bool {
		return choices[i].Metric+choices[i].InterfaceMetric < choices[j].Metric+choices[j].InterfaceMetric
	})
	var nic netcard.Adapter
	var gateway string
	for _, r := range choices {
		if r.Destination != "0.0.0.0/0" || net.ParseIP(r.NextHop).To4() == nil || r.NextHop == "0.0.0.0" {
			continue
		}
		for _, a := range inv.Adapters {
			if a.Index == r.Index && a.Status == "Up" {
				nic = a
				gateway = r.NextHop
				break
			}
		}
		if gateway != "" {
			break
		}
	}
	if gateway == "" {
		return "", nic, errors.New("未找到启用的 IPv4 默认网关")
	}
	return gateway, nic, nil
}

// DNSWeb contrasts the same web hostname across resolvers. Shared DNS servers
// appear once under a combined label so their loss is never counted twice.
func DNSWeb(inv netcard.Inventory) (Workspace, error) {
	gw, nic, err := DefaultGateway(inv)
	if err != nil {
		return Workspace{}, err
	}
	w := Workspace{Name: "网页打不开 / DNS 专查", Targets: []Target{{IP: gw, Name: "默认网关", Protocol: "icmp", Role: "gateway", Group: "本机出口"}}}
	add := func(ip, name, role string) {
		for i, t := range w.Targets {
			if t.Protocol == "dns" && t.IP == ip {
				w.Targets[i].Name += " / " + name
				return
			}
		}
		w.Targets = append(w.Targets, Target{IP: ip, Name: name, Protocol: "dns", Group: "DNS", Role: role})
	}
	local := ""
	for _, d := range nic.DNS {
		if ip := net.ParseIP(d); ip != nil {
			local = ip.String()
			break
		}
	}
	if local == "" {
		return Workspace{}, errors.New("默认出口网卡没有配置系统 DNS，请核对网卡设置")
	}
	add(local, "系统 DNS", "lan-dns")
	add("223.5.5.5", "阿里 DNS", "wan-dns")
	add("119.29.29.29", "腾讯 DNS", "wan-dns")
	w.Targets = append(w.Targets, Target{IP: "www.baidu.com", Name: "百度 HTTPS", Protocol: "https", Port: 443, Group: "网页访问", Role: "destination"})
	return w.Normalize()
}
