// Package firewall inspects Windows inbound policy without changing it.
package firewall

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type Network struct {
	Name    string `json:"name"`
	Profile string `json:"profile"`
}
type Profile struct {
	Name           string `json:"name"`
	Enabled        bool   `json:"enabled"`
	DefaultInbound string `json:"defaultInbound"`
	BlockAll       bool   `json:"blockAll"`
}
type Rule struct {
	Name        string `json:"name"`
	Profile     string `json:"profile"`
	Action      string `json:"action"`
	Conditional bool   `json:"conditional"`
}
type Report struct {
	Networks   []Network `json:"networks"`
	Profiles   []Profile `json:"profiles"`
	Rules      []Rule    `json:"rules"`
	Protocol   string    `json:"protocol"`
	Port       int       `json:"port"`
	Conclusion string    `json:"conclusion"`
	Guidance   string    `json:"guidance"`
}
type ruleData struct {
	Name       string
	Profiles   int
	Protocol   int
	Ports      string
	Allow      bool
	Restricted bool
}
type policy struct {
	Active   int
	Networks []Network
	Profiles []Profile
	Rules    []ruleData
}

func matchPort(raw string, port int) bool {
	if strings.TrimSpace(raw) == "" {
		// Windows uses an empty port filter for an unrestricted rule.
		return true
	}
	for _, v := range strings.Split(raw, ",") {
		v = strings.TrimSpace(v)
		if v == "*" {
			return true
		}
		a, b, pair := strings.Cut(v, "-")
		lo, e := strconv.Atoi(a)
		if e != nil {
			continue
		}
		hi := lo
		if pair {
			hi, e = strconv.Atoi(b)
			if e != nil {
				continue
			}
		}
		if lo >= 1 && hi <= 65535 && port >= lo && port <= hi {
			return true
		}
	}
	return false
}
func profiles(mask int) string {
	var names []string
	for i, n := range []string{"域", "专用", "公用"} {
		if mask&(1<<i) != 0 {
			names = append(names, n)
		}
	}
	return strings.Join(names, " / ")
}
func analyze(p policy, proto string, port int) Report {
	r := Report{Networks: p.Networks, Profiles: p.Profiles, Rules: []Rule{}, Protocol: proto, Port: port, Guidance: "先核对服务确实监听所选网卡。如果需要放行，在「高级安全 Windows Defender 防火墙 → 入站规则」中限定协议、端口、程序、现场子网和实际网络配置文件。"}
	if r.Networks == nil {
		r.Networks = []Network{}
	}
	if port == 0 {
		r.Conclusion = "选择服务的 TCP 或 UDP 端口，查看入站规则。"
		return r
	}
	if p.Active&7 == 0 {
		r.Conclusion = "没有读到当前活动网络，暂时无法判断规则是否适用。"
		return r
	}
	ipproto := 6
	if proto == "UDP" {
		ipproto = 17
	}
	var allow, block int
	for _, raw := range p.Rules {
		if raw.Profiles&p.Active == 0 || (raw.Protocol != 256 && raw.Protocol != ipproto) || !matchPort(raw.Ports, port) {
			continue
		}
		action := "放行"
		if !raw.Allow {
			action = "阻止"
			block++
		} else {
			allow++
		}
		r.Rules = append(r.Rules, Rule{raw.Name, profiles(raw.Profiles & p.Active), action, raw.Restricted})
	}
	r.Conclusion = fmt.Sprintf("当前配置文件匹配 %d 条放行、%d 条阻止规则。", allow, block)
	switch {
	case block > 0:
		r.Conclusion += " 命中的阻止规则优先，请核对来源、服务和程序范围。"
	case allow > 0:
		r.Conclusion += " 需同时满足规则范围，再从对端实测。"
	default:
		r.Conclusion += " 请核对默认入站策略、程序规则和系统动态端口规则。"
	}
	for i, n := range []string{"域", "专用", "公用"} {
		if p.Active&(1<<i) == 0 {
			continue
		}
		for _, pr := range p.Profiles {
			if pr.Name != n {
				continue
			}
			if !pr.Enabled {
				r.Conclusion += " " + n + "配置文件的防火墙已关闭。"
			} else if pr.BlockAll {
				r.Conclusion += " " + n + "配置文件已开启阻止所有入站连接。"
			}
		}
	}
	return r
}
func Check(ctx context.Context, protocol string, port int) (Report, error) {
	proto := strings.ToUpper(strings.TrimSpace(protocol))
	if port < 0 || port > 65535 || proto != "" && proto != "TCP" && proto != "UDP" || port > 0 && proto == "" {
		return Report{}, errors.New("请选择 TCP 或 UDP，端口范围为 1–65535")
	}
	p, e := inspect(ctx, port != 0)
	if e != nil {
		return Report{}, e
	}
	return analyze(p, proto, port), nil
}
