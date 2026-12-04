// SPDX-License-Identifier: GPL-3.0-only
package packetdiag

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func (a *Analyzer) observeDNS(p packet, at time.Time) {
	raw := p.data
	if p.protocol == 6 {
		if len(raw) < 2 || int(be.Uint16(raw)) > len(raw)-2 {
			return
		}
		raw = raw[2 : 2+int(be.Uint16(raw))]
	}
	var msg dnsmessage.Message
	if len(raw) < 12 || len(raw) > 8192 || msg.Unpack(raw) != nil || len(msg.Questions) != 1 {
		return
	}
	name := label([]byte(msg.Questions[0].Name.String()))
	key := dnsKey{p.route(), msg.ID, p.protocol, name}
	if !msg.Response && p.dp == 53 {
		if _, ok := a.dns[key]; !ok && len(a.dns) < 2048 {
			a.dns[key] = at
		}
		return
	}
	if !msg.Response || p.sp != 53 {
		return
	}
	key.route = key.route.reverse()
	elapsed, paired := a.dns[key]
	delete(a.dns, key)
	target := p.route().a.String()
	switch msg.RCode {
	case dnsmessage.RCodeServerFailure:
		a.count("dns-failed", "DNS 服务器解析失败", target, name+" · SERVFAIL")
	case dnsmessage.RCodeNameError:
		a.count("dns-failed", "DNS 域名不存在", target, name+" · NXDOMAIN")
	default:
		if paired && at.Sub(elapsed) > 500*time.Millisecond {
			a.count("dns-slow", "DNS 响应偏慢", target, name+" · 单次响应超过 500 毫秒")
		}
	}
}
func (a *Analyzer) observeDHCP(p packet, mac string) {
	raw := p.data
	if mac == "" || len(raw) < 240 || raw[0] != 2 || !bytes.Equal(raw[236:240], []byte{99, 130, 83, 99}) {
		return
	}
	relay, _ := netip.AddrFromSlice(raw[24:28])
	server := p.src
	var typ byte
	for v := raw[240:]; len(v) > 0; {
		code := v[0]
		v = v[1:]
		if code == 255 {
			break
		}
		if code == 0 {
			continue
		}
		if len(v) < 1 || int(v[0]) > len(v)-1 {
			return
		}
		n := int(v[0])
		item := v[1 : 1+n]
		v = v[1+n:]
		if code == 53 && n == 1 {
			typ = item[0]
		}
		if code == 54 && n == 4 {
			server, _ = netip.AddrFromSlice(item)
		}
	}
	if (typ != 2 && typ != 5) || !server.IsGlobalUnicast() || server == netip.AddrFrom4([4]byte{255, 255, 255, 255}) {
		return
	}
	k := dhcpKey{p.vlan, relay.String()}
	if a.dhcp[k] == nil && len(a.dhcp) < 64 {
		a.dhcp[k] = make(map[string]Device)
	}
	if m := a.dhcp[k]; m != nil && len(m) < 24 {
		identity := server.String() + "/" + mac
		if !relay.IsUnspecified() {
			identity = server.String()
		}
		m[identity] = a.device(server.String(), mac)
	}
}
func (a *Analyzer) observeCamera(p packet, at time.Time) {
	if len(p.data) == 0 || len(p.data) > 16384 || !bytes.Contains(p.data, []byte("<")) {
		return
	}
	const sadp = "海康 SADP"
	protocol := "ONVIF"
	if p.sp == 37020 || p.dp == 37020 {
		protocol = sadp
	}
	d := xml.NewDecoder(bytes.NewReader(p.data))
	var request, reply, failed string
	var sadpReply, sadpRequest, onvifProbe, onvifMatch bool
	for i := 0; i < 512; i++ {
		t, err := d.Token()
		if err != nil {
			break
		}
		start, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		switch strings.ToLower(start.Name.Local) {
		case "probe":
			onvifProbe = true
			if protocol == sadp {
				sadpRequest = true
			}
		case "probeack":
			sadpReply = true
		case "probematch", "probematches":
			onvifMatch = true
		case "fault":
			if protocol != "ONVIF" {
				continue
			}
			failed = "SOAP 设备故障"
		case "uuid", "messageid", "relatesto", "result":
			var value string
			if d.DecodeElement(&value, &start) != nil {
				return
			}
			value = label([]byte(value))
			value = strings.ToLower(strings.TrimPrefix(strings.ToLower(value), "urn:uuid:"))
			switch strings.ToLower(start.Name.Local) {
			case "uuid":
				request = value
				reply = value
			case "messageid":
				if protocol != "ONVIF" {
					continue
				}
				request = value
			case "relatesto":
				reply = value
			case "result":
				if value == "riskpassword" {
					failed = "设备拒绝操作，新密码不符合设备规则（riskPassword）。"
				}
				if value == "failed" || value == "failure" {
					failed = "设备返回失败（failed）。"
				}
			}
		}
	}
	if failed != "" {
		a.count("camera-error", protocol+" 回包异常", p.src.String(), failed)
	}
	key := func(id string) string { return fmt.Sprintf("%s/%d/%s", protocol, p.vlan, id) }
	if reply != "" && (sadpReply || onvifMatch || failed != "") {
		delete(a.camera, key(reply))
		return
	}
	if request != "" && (protocol == sadp && sadpRequest || protocol != "海康 SADP" && onvifProbe) && len(a.camera) < 256 {
		atKey := key(request)
		if _, exists := a.camera[atKey]; !exists {
			a.camera[atKey] = timed{at, protocol + " · " + p.dst.String()}
		}
	}
}

func sortedDevices(devices map[string]Device) []Device {
	out := make([]Device, 0, len(devices))
	for _, device := range devices {
		out = append(out, device)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IP != out[j].IP {
			return out[i].IP < out[j].IP
		}
		return out[i].MAC < out[j].MAC
	})
	return out
}
func (a *Analyzer) Report(now time.Time) Report {
	r := Report{Frames: a.frames, Findings: []Finding{}, Neighbors: []Neighbor{}}
	for _, v := range a.neighbors {
		r.Neighbors = append(r.Neighbors, v)
	}
	sort.Slice(r.Neighbors, func(i, j int) bool {
		x, y := r.Neighbors[i], r.Neighbors[j]
		return x.MAC+"/"+x.Port+"/"+x.Protocol < y.MAC+"/"+y.Port+"/"+y.Protocol
	})
	for _, hint := range a.routing {
		r.Routing = append(r.Routing, hint)
	}
	sort.Slice(r.Routing, func(i, j int) bool { return r.Routing[i].key() < r.Routing[j].key() })
	seen := make(map[[3]string]Finding, len(a.findings))
	for k, v := range a.findings {
		seen[k] = v
	}
	pending := func(kind, title, target, detail string) {
		k := [3]string{kind, target, detail}
		v := seen[k]
		v.Kind, v.Title, v.Target, v.Detail = kind, title, target, detail
		v.Count++
		seen[k] = v
	}
	for f, v := range a.syns {
		if now.Sub(v.at) >= 2*time.Second {
			pending("tcp-no-reply", "TCP 建连未看到回应", f.b.String(), "已观察至少 2 秒，未抓到匹配的 SYN-ACK 或 RST。")
		}
	}
	for k, at := range a.dns {
		if now.Sub(at) >= 2*time.Second {
			pending("dns-timeout", "DNS 查询未见回包", k.route.b.String(), k.name)
		}
	}
	for _, v := range a.camera {
		if now.Sub(v.at) >= 2*time.Second {
			pending("camera-timeout", "安防发现未见回包", v.label, "未抓到与本次查询标识匹配的回包。")
		}
	}
	for _, v := range seen {
		r.Findings = append(r.Findings, v)
	}
	for k, rows := range a.arp {
		if len(rows) >= 2 {
			r.Findings = append(r.Findings, Finding{Kind: "arp-conflict", Title: "ARP 地址冲突", Target: k.ip, Detail: vlanLabel(k.vlan), Devices: sortedDevices(rows)})
		}
	}
	for k, rows := range a.dhcp {
		if len(rows) >= 2 {
			r.Findings = append(r.Findings, Finding{Kind: "dhcp-multiple", Title: "检测到多个 DHCP 服务器回应", Detail: vlanLabel(k.vlan), Devices: sortedDevices(rows)})
		}
	}
	for d := range a.ghost {
		r.Findings = append(r.Findings, Finding{Kind: "foreign-subnet", Title: "异网段设备", Target: d.IP, Devices: []Device{d}})
	}
	sort.Slice(r.Findings, func(i, j int) bool {
		x, y := r.Findings[i], r.Findings[j]
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		if x.Count != y.Count {
			return x.Count > y.Count
		}
		return x.Target+"/"+x.Detail+"/"+deviceOrder(x) < y.Target+"/"+y.Detail+"/"+deviceOrder(y)
	})
	r.Findings = r.Findings[:min(96, len(r.Findings))]
	r.Brief = r.brief(false)
	r.Redacted = r.brief(true)
	return r
}
func deviceOrder(f Finding) string {
	if len(f.Devices) > 0 {
		return f.Devices[0].IP + "/" + f.Devices[0].MAC
	}
	return ""
}
func vlanLabel(vlan uint16) string {
	if vlan > 0 {
		return fmt.Sprintf("VLAN %d", vlan)
	}
	return "未读到 VLAN 标签"
}

func (r Report) brief(masked bool) string {
	var out strings.Builder
	fmt.Fprintf(&out, "## NetPulse 抓包诊断\n共采集 %d 帧。以下是本次观测窗口内的线索。\n", r.Frames)
	if len(r.Neighbors) == 0 && len(r.Findings) == 0 && len(r.Routing) == 0 {
		out.WriteString("- 本轮未捕获可确认的链路或故障线索。\n")
	}
	for _, n := range r.Neighbors[:min(8, len(r.Neighbors))] {
		if masked {
			fmt.Fprintf(&out, "- %s 发现一条交换机端口线索（设备名、端口号和管理地址已隐藏）\n", n.Protocol)
		} else {
			fmt.Fprintf(&out, "- %s：%s · %s · 端口 %s · %s · 管理地址 %s · %s\n", n.Protocol, n.Name, n.Model, n.Port, n.PortDescription, n.Management, vlanLabel(uint16(n.VLAN)))
		}
	}
	for _, h := range r.Routing[:min(12, len(r.Routing))] {
		fmt.Fprintf(&out, "- %s 路由组播线索", h.Protocol)
		if !masked {
			fmt.Fprintf(&out, " · 源地址 %s", h.Source)
			if h.Group != nil {
				fmt.Fprintf(&out, " · 组 %d", *h.Group)
			}
			if h.Priority != nil {
				fmt.Fprintf(&out, " · 优先级 %d", *h.Priority)
			}
			for _, item := range []struct{ label, value string }{{"状态", h.State}, {"虚拟网关", h.VirtualIP}, {"Router ID", h.RouterID}, {"候选直连网段", h.Network}} {
				if item.value != "" {
					fmt.Fprintf(&out, " · %s %s", item.label, item.value)
				}
			}
		}
		out.WriteByte('\n')
	}
	for _, f := range r.Findings[:min(16, len(r.Findings))] {
		fmt.Fprintf(&out, "- %s", f.Title)
		if f.Count > 0 {
			fmt.Fprintf(&out, " · %d 次", f.Count)
		}
		if masked {
			if len(f.Devices) > 0 {
				fmt.Fprintf(&out, " · %d 台设备", len(f.Devices))
			}
		} else {
			for _, s := range []string{f.Target, f.Detail} {
				if s != "" {
					fmt.Fprintf(&out, " · %s", s)
				}
			}
			for _, d := range f.Devices[:min(6, len(f.Devices))] {
				fmt.Fprintf(&out, " · %s %s %s", d.IP, d.MAC, d.Vendor)
			}
		}
		out.WriteByte('\n')
	}
	return out.String()
}
