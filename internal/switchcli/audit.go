package switchcli

import (
	"encoding/json"
	"errors"
	"fmt"
	"netpulse/data"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ConfigInput struct {
	Name string `json:"name"`
	Text string `json:"text"`
}
type TrunkLink struct {
	Left      string `json:"left"`
	LeftPort  string `json:"leftPort"`
	Right     string `json:"right"`
	RightPort string `json:"rightPort"`
}
type Finding struct {
	Device string `json:"device"`
	Port   string `json:"port"`
	Line   int    `json:"line"`
	Level  string `json:"level"`
	Title  string `json:"title"`
	Action string `json:"action"`
}
type auditPort struct {
	name  string
	line  int
	trunk bool
	group string
	mode  string
	vlans *vlanSet
}

var auditName = regexp.MustCompile(`^[\pL\pN_.:/ -]{1,96}$`)
var clearPW = regexp.MustCompile(`(?i)(?:^| )(?:password (?:simple |0 |7 )?|cipher-text-disabled |community (?:read |write )?simple |authentication-mode password simple )([^ ]+)`)

type LogTranslation struct {
	Matched bool   `json:"matched"`
	Vendor  string `json:"vendor"`
	Title   string `json:"title"`
	Action  string `json:"action"`
}
type logRule struct {
	Vendor, Pattern, Title, Action string
	re                             *regexp.Regexp
}

var logRules = func() []logRule {
	var rules []logRule
	if err := json.Unmarshal(data.SwitchSyslog, &rules); err != nil {
		panic(err)
	}
	for i := range rules {
		rules[i].re = regexp.MustCompile("(?i)" + rules[i].Pattern)
	}
	return rules
}()

func TranslateLog(line string) LogTranslation {
	if len(line) > 8192 {
		line = line[:8192]
	}
	for _, r := range logRules {
		if r.re.MatchString(line) {
			return LogTranslation{true, r.Vendor, r.Title, r.Action}
		}
	}
	return LogTranslation{}
}

// A VLAN bitmap avoids allocating thousands of map entries per trunk.
type vlanSet [64]uint64

func (v *vlanSet) has(n int) bool { return v[n/64]&(1<<uint(n%64)) != 0 }
func (v *vlanSet) apply(other *vlanSet, remove bool) {
	for i := range v {
		if remove {
			v[i] &^= other[i]
		} else {
			v[i] |= other[i]
		}
	}
}
func vlanList(s string) (*vlanSet, bool) {
	v := new(vlanSet)
	s = strings.ReplaceAll(s, " to ", "-")
	if s == "all" {
		for i := range v {
			v[i] = ^uint64(0)
		}
		return v, true
	}
	if s == "none" {
		return v, true
	}
	tokens := strings.Fields(strings.ReplaceAll(s, ",", " "))
	if len(tokens) == 0 || len(tokens) > 512 {
		return nil, false
	}
	for _, t := range tokens {
		a, b, r := strings.Cut(t, "-")
		lo, e := strconv.Atoi(a)
		if e != nil || lo < 1 || lo > 4094 {
			return nil, false
		}
		hi := lo
		if r {
			hi, e = strconv.Atoi(b)
			if e != nil || hi < lo || hi > 4094 {
				return nil, false
			}
		}
		for j := lo / 64; j <= hi/64; j++ {
			mask := ^uint64(0)
			if j == lo/64 {
				mask <<= uint(lo % 64)
			}
			if j == hi/64 {
				mask &= ^uint64(0) >> uint(63-hi%64)
			}
			v[j] |= mask
		}
	}
	return v, true
}
func configureVLAN(p *auditPort, s string) {
	const cisco = "switchport trunk allowed vlan "
	for _, cmd := range []string{cisco, "port trunk allow-pass vlan ", "port trunk permit vlan ", "undo port trunk allow-pass vlan ", "undo port trunk permit vlan "} {
		if !strings.HasPrefix(s, cmd) {
			continue
		}
		spec := strings.TrimPrefix(s, cmd)
		mode := "replace"
		if cmd == cisco {
			for _, op := range []string{"add", "remove", "except"} {
				if strings.HasPrefix(spec, op+" ") {
					mode = op
					spec = strings.TrimPrefix(spec, op+" ")
					break
				}
			}
		} else if strings.HasPrefix(cmd, "undo ") {
			mode = "remove"
		} else {
			mode = "add"
		}
		vals, ok := vlanList(spec)
		if !ok {
			p.vlans = nil
			return
		}
		if mode == "replace" {
			p.vlans = vals
			return
		}
		if p.vlans == nil || mode == "except" {
			if cmd == cisco {
				p.vlans, _ = vlanList("all")
			} else {
				p.vlans, _ = vlanList("1")
			}
		}
		p.vlans.apply(vals, mode == "remove" || mode == "except")
		return
	}
}
func Audit(inputs []ConfigInput, links []TrunkLink) ([]Finding, error) {
	if len(inputs) == 0 || len(inputs) > 16 || len(links) > 128 {
		return nil, errors.New("请选择 1–16 份配置，互联关系最多 128 条")
	}
	devices := map[string]map[string]*auditPort{}
	linked := map[[2]string]bool{}
	for _, l := range links {
		linked[[2]string{l.Left, strings.ToLower(strings.TrimSpace(l.LeftPort))}] = true
		linked[[2]string{l.Right, strings.ToLower(strings.TrimSpace(l.RightPort))}] = true
	}
	totalBytes := 0
	out := []Finding{}
	for _, in := range inputs {
		if !auditName.MatchString(in.Name) || devices[in.Name] != nil || len(in.Text) == 0 || len(in.Text) > 2<<20 {
			return nil, errors.New("配置名需唯一，单份文本限 2 MiB")
		}
		totalBytes += len(in.Text)
		if totalBytes > 8<<20 {
			return nil, errors.New("所选配置合计最多 8 MiB")
		}
		ports := map[string]*auditPort{}
		devices[in.Name] = ports
		var current *auditPort
		stp := false
		remaining := in.Text
		for i := 0; remaining != ""; i++ {
			var raw string
			raw, remaining, _ = strings.Cut(remaining, "\n")
			if len(raw) > 64<<10 {
				return nil, errors.New("配置中有超过 64 KiB 的单行，请检查文本格式")
			}
			s := strings.ToLower(strings.TrimSpace(raw))
			fields := strings.Fields(s)
			if len(fields) == 0 {
				continue
			}
			if s == "!" || s == "#" || s == "exit" || s == "quit" {
				current = nil
				continue
			}
			if fields[0] == "interface" {
				if len(fields) == 3 && (fields[1] == "bridge-aggregation" || fields[1] == "route-aggregation" || fields[1] == "eth-trunk" || fields[1] == "port-channel") {
					fields = []string{"interface", fields[1] + fields[2]}
				}
				current = nil
				if len(fields) == 2 && auditName.MatchString(fields[1]) {
					if len(ports) >= 4096 && ports[fields[1]] == nil {
						return nil, errors.New("单份配置最多检查 4096 个接口")
					}
					current = &auditPort{name: fields[1], line: i + 1}
					ports[current.name] = current
				}
				continue
			}
			add := func(level, title, action string) {
				p := ""
				if current != nil {
					p = current.name
				}
				if len(out) < 2048 {
					out = append(out, Finding{in.Name, p, i + 1, level, title, action})
				}
			}
			switch {
			case s == "undo stp enable" || s == "stp disable" || s == "no spanning-tree" || strings.HasPrefix(s, "no spanning-tree vlan "):
				add("warning", "配置显式关闭了生成树防环", "核对作用范围，确认该网段是否另有防环保护。")
			case s == "stp enable" || s == "stp global enable" || strings.HasPrefix(s, "spanning-tree mode ") || s == "spanning-tree":
				if current == nil {
					stp = true
				}
			case s == "telnet server enable" || s == "telnet server enable all" || s == "ip telnet server" || s == "protocol inbound all" || strings.HasPrefix(s, "transport input ") && (strings.Contains(s, "telnet") || strings.HasSuffix(s, " all")) || s == "protocol inbound telnet":
				add("danger", "管理入口允许明文 Telnet", "先验证 SSH 或 Console 可用，再计划收紧远程管理。")
			}
			if m := clearPW.FindStringSubmatch(s); len(m) > 1 && !strings.HasPrefix(s, "description ") && !strings.HasPrefix(s, "no ") && !strings.HasPrefix(s, "undo ") {
				switch m[1] {
				case "cipher", "hash", "irreversible-cipher", "irreversible-hash", "encrypted", "encryption", "min-length", "aging", "policy", "5", "8", "9":
				default:
					title := "发现明文或可逆凭据写法"
					switch m[1] {
					case "admin", "admin123", "password", "123456", "cisco", "huawei", "h3c", "ruijie":
						title = "发现常见弱口令"
					}
					add("danger", title, "核对本地账号和设备支持的加密方式，安排轮换。")
				}
			}
			if current == nil {
				continue
			}
			if s == "switchport mode trunk" || s == "port link-type trunk" {
				current.trunk = true
			}
			if len(fields) >= 2 {
				switch fields[0] {
				case "eth-trunk", "channel-group", "port-group", "port-channel":
					current.group = fields[0] + "/" + fields[1]
					if len(fields) == 4 && fields[2] == "mode" {
						switch fields[3] {
						case "on":
							current.mode = "static"
						case "active", "passive":
							current.mode = "lacp"
						case "auto", "desirable":
							current.mode = "pagp"
						}
					}
				}
			}
			if strings.HasPrefix(s, "port link-aggregation group ") {
				current.group = "comware/" + fields[len(fields)-1]
			}
			switch s {
			case "link-aggregation mode dynamic", "mode lacp-static", "mode lacp-dynamic":
				current.mode = "lacp"
			case "undo link-aggregation mode", "link-aggregation mode static", "mode manual load-balance":
				current.mode = "static"
			}
			if linked[[2]string{in.Name, current.name}] {
				configureVLAN(current, s)
			}
		}
		if !stp {
			out = append(out, Finding{Device: in.Name, Level: "info", Title: "配置中未看到全局生成树启用记录", Action: "检查运行状态和厂商默认值；仅凭备份不能确认防环是否关闭。"})
		}
	}
	peers := map[[2]string][]*auditPort{}
	seen := map[[4]string]bool{}
	used := map[[2]string]bool{}
	for _, l := range links {
		lp, rp := strings.ToLower(strings.TrimSpace(l.LeftPort)), strings.ToLower(strings.TrimSpace(l.RightPort))
		a, b := devices[l.Left][lp], devices[l.Right][rp]
		if a == nil || b == nil || l.Left == l.Right {
			return nil, errors.New("互联的设备和接口须与配置中的完整名称一致")
		}
		if seen[[4]string{l.Left, lp, l.Right, rp}] || seen[[4]string{l.Right, rp, l.Left, lp}] {
			continue
		}
		seen[[4]string{l.Left, lp, l.Right, rp}] = true
		lhs, rhs := [2]string{l.Left, lp}, [2]string{l.Right, rp}
		if used[lhs] || used[rhs] {
			return nil, errors.New("同一物理接口被连到多个端口，请核对互联关系")
		}
		used[lhs], used[rhs] = true, true
		for _, pair := range []struct {
			one, other string
			p          *auditPort
		}{{l.Left, l.Right, a}, {l.Right, l.Left, b}} {
			k := [2]string{pair.one, pair.other}
			peers[k] = append(peers[k], pair.p)
		}
		if a.trunk && b.trunk && a.vlans != nil && b.vlans != nil {
			var dif []int
			for n := 1; n <= 4094; n++ {
				if a.vlans.has(n) != b.vlans.has(n) {
					dif = append(dif, n)
				}
			}
			if len(dif) > 0 {
				out = append(out, Finding{l.Left, a.name, a.line, "warning", fmt.Sprintf("两端 Trunk 放行列表不同，涉及 %d 个 VLAN", len(dif)), fmt.Sprintf("对照 %s 的 %s，先核对 VLAN %v 的业务需求。", l.Right, b.name, dif[:min(8, len(dif))])})
			}
		}
	}
	for k, ps := range peers {
		if len(ps) < 2 {
			continue
		}
		first := ""
		seenModes := map[string]bool{}
		for _, p := range ps {
			if p.group == "" {
				out = append(out, Finding{k[0], p.name, p.line, "warning", "到同一设备有多条链路，此口未见聚合配置", "检查 LACP、堆叠或生成树阻塞状态，确认是否为设计中的备用链路。"})
				continue
			}
			if first == "" {
				first = p.group
			} else if p.group != first && !seenModes["split"] {
				out = append(out, Finding{k[0], p.name, p.line, "warning", "到同一设备的链路分属不同聚合组", "核对两端布线和设计，确认这些接口是否应该加入同一个组。"})
				seenModes["split"] = true
			}
			mode := p.mode
			if mode == "" {
				family, id, _ := strings.Cut(p.group, "/")
				names := []string{}
				switch family {
				case "comware":
					names = []string{"bridge-aggregation" + id, "route-aggregation" + id}
				case "eth-trunk":
					names = []string{"eth-trunk" + id}
				case "channel-group", "port-group":
					names = []string{"port-channel" + id}
				}
				for _, n := range names {
					if lag := devices[k[0]][n]; lag != nil {
						mode = lag.mode
						break
					}
				}
			}
			if seenModes[mode] {
				continue
			}
			seenModes[mode] = true
			switch mode {
			case "static":
				out = append(out, Finding{k[0], p.name, p.line, "warning", "上联使用静态聚合，未启用 LACP 协商", "核对对端模式、布线与选中成员；若为有意配置的静态组，请按设计核对。"})
			case "pagp":
				out = append(out, Finding{k[0], p.name, p.line, "info", "上联使用 PAgP 协商", "核对对端是否支持 PAgP，以及聚合成员是否已选中。"})
			case "":
				out = append(out, Finding{k[0], p.name, p.line, "info", "已找到聚合组，配置未说明协商模式", "读取两端聚合运行状态，核对是否使用 LACP 及实际选中的成员。"})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Device == out[j].Device {
			return out[i].Line < out[j].Line
		}
		return out[i].Device < out[j].Device
	})
	return out, nil
}
