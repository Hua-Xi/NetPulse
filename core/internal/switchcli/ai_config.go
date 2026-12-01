package switchcli

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var interfaceLine = regexp.MustCompile(`^interface (?:GigabitEthernet|GigabitEthernet |GE|FastEthernet|TenGigabitEthernet|Ethernet|ethernet |gigabitethernet )([0-9]{1,3}/){1,3}[0-9]{1,3}$`)
var labelLine = regexp.MustCompile(`^[一-龥A-Za-z0-9][一-龥A-Za-z0-9 _.-]{0,63}$`)
var destructive = regexp.MustCompile(`(?i)\b(reboot|reload|erase|format|reset|bootrom|delete|shutdown)\b`)

func vid(s string) bool {
	n, e := strconv.Atoi(s)
	return e == nil && n >= 1 && n <= 4094 && strconv.Itoa(n) == s
}

// Each expression consumes a whole line. Scope transitions keep terminal commands
// out of the device configuration language, including on mixed-mode platforms.
type configGrammar struct {
	scope, next string
	line        *regexp.Regexp
}

func grammar(scope, next, expr string) configGrammar {
	return configGrammar{scope, next, regexp.MustCompile("(?i)^(?:" + expr + ")$")}
}

const ipv4 = `(?:[0-9]{1,3}\.){3}[0-9]{1,3}`
const number = `[0-9]{1,5}`
const vlans = number + `(?:(?:,|-| to | )` + number + `)*`

var platformRules = map[bool][]configGrammar{
	false: {
		grammar("global", "iface", `interface (?:vlan|port-channel) ?`+number),
		grammar("global", "ospf", `router ospf `+number),
		grammar("global", "acl", `ip access-list standard [A-Za-z0-9_-]{1,32}`),
		grammar("global", "", `ip route `+ipv4+" "+ipv4+" "+ipv4),
		grammar("global", "", `(?:ntp server|logging host) `+ipv4),
		grammar("iface", "", `switchport mode (?:access|trunk)`),
		grammar("iface", "", `switchport trunk allowed vlan (?:add )?`+vlans),
		grammar("iface", "", `power inline auto(?: max `+number+`)?`),
		grammar("iface", "", `channel-group `+number+` mode (?:active|passive)`),
		grammar("iface", "", `ip access-group [A-Za-z0-9_-]{1,32} (?:in|out)`),
		grammar("ospf", "", `network `+ipv4+" "+ipv4+" area (?:"+number+"|"+ipv4+")"),
		grammar("acl", "", `(?:permit|deny) (?:any|host `+ipv4+"|"+ipv4+" "+ipv4+")"),
	},
	true: {
		grammar("global", "iface", `interface (?:Vlanif|Vlan-interface|Eth-Trunk|Bridge-Aggregation) ?`+number),
		grammar("global", "ospf", `ospf `+number+`(?: router-id `+ipv4+`)?`),
		grammar("ospf", "area", `area (?:`+number+"|"+ipv4+")"),
		grammar("area", "", `network `+ipv4+" "+ipv4),
		grammar("global", "acl", `acl (?:number )?[23][0-9]{3}`),
		grammar("acl", "", `rule (?:`+number+` )?(?:permit|deny) source (?:any|`+ipv4+" "+ipv4+")"),
		grammar("global", "", `ip route-static `+ipv4+" (?:"+ipv4+"|[0-9]{1,2}) "+ipv4),
		grammar("global", "", `(?:ntp-service unicast-server|info-center loghost) `+ipv4),
		grammar("iface", "", `port link-type (?:access|trunk)`),
		grammar("iface", "", `port trunk (?:allow-pass|permit) vlan `+vlans),
		grammar("iface", "", `(?:poe enable|mode lacp-static|link-aggregation mode dynamic)`),
		grammar("iface", "", `(?:eth-trunk|port link-aggregation group) `+number),
	},
}

// ConfigLines validates the entire proposal before any line is sent.
func ConfigLines(vendor, raw string) ([]string, error) {
	h := vendor == "huawei" || vendor == "h3c"
	bad := errors.New("配置范围或视图不匹配，请逐行核对；最多 30 行，禁止清空、删除、重启和保存配置")
	if (!h && vendor != "ruijie" && vendor != "cisco") || len(raw) > 6000 || destructive.MatchString(raw) {
		return nil, bad
	}
	lines := strings.Split(raw, "\n")
	enter, leave, back, access := "configure terminal", "end", "exit", "switchport access vlan "
	if h {
		enter, leave, back, access = "system-view", "return", "quit", "port default vlan "
		if vendor == "h3c" {
			access = "port access vlan "
		}
	}
	if len(lines) < 3 || len(lines) > 30 || lines[0] != enter || lines[len(lines)-1] != leave {
		return nil, bad
	}
	scope := "global"
	for i, line := range lines[1 : len(lines)-1] {
		if len(line) > 192 {
			return nil, bad
		}
		switch {
		case line == back && scope != "global":
			if scope == "area" {
				scope = "ospf"
			} else {
				scope = "global"
			}
		case scope == "global" && interfaceLine.MatchString(line):
			scope = "iface"
		case scope == "global" && strings.HasPrefix(line, "vlan ") && vid(line[5:]):
			scope = "vlan"
		case (scope == "iface" || scope == "vlan") && strings.HasPrefix(line, "description ") && labelLine.MatchString(line[12:]):
		case scope == "vlan" && strings.HasPrefix(line, "name ") && labelLine.MatchString(line[5:]):
		case scope == "iface" && strings.HasPrefix(line, access) && vid(strings.TrimPrefix(line, access)):
		case scope == "iface" && ipAddressLine.MatchString(line):
		default:
			matched := false
			for _, r := range platformRules[h] {
				if scope == r.scope && r.line.MatchString(line) {
					if r.next != "" {
						scope = r.next
					}
					matched = true
					break
				}
			}
			if !matched {
				return nil, fmt.Errorf("第 %d 行：%w", i+2, bad)
			}
		}
	}
	return lines, nil
}

var ipAddressLine = regexp.MustCompile("^ip address " + ipv4 + " " + ipv4 + "$")
