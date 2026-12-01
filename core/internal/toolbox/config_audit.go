package toolbox

import "strings"

func auditConfig(lines []string) []Warning {
	warnings := []Warning{}
	hasLoopProtection, switchPort := false, 0
	for i, raw := range lines {
		words := strings.Fields(strings.ToLower(raw))
		line := strings.Join(words, " ")
		if line == "" || strings.HasPrefix(line, "!") || strings.HasPrefix(line, "#") {
			continue
		}
		warn := func(text string) { warnings = append(warnings, Warning{i + 1, text}) }
		switch {
		case line == "telnet server enable", line == "transport input telnet", line == "transport input all", line == "transport input ssh telnet", line == "transport input telnet ssh":
			warn("启用了明文远程登录，可以切换到 SSH。")
		case line == "ip http server", line == "http server enable":
			warn("管理页启用明文 HTTP，建议检查 HTTPS 设置。")
		case strings.HasPrefix(line, "snmp-server community "), strings.HasPrefix(line, "snmp-agent community "):
			i := 2
			if words[0] == "snmp-agent" && (words[i] == "read" || words[i] == "write") {
				i++
			}
			if i < len(words) && (words[i] == "public" || words[i] == "private") {
				warn("使用了设备常见的默认 SNMP 团体字，请更换并限制管理来源。")
			} else {
				warn("配置使用 SNMP 团体字，请核对访问范围和权限。")
			}
		case line == "stp disable", strings.HasPrefix(line, "no spanning-tree "), line == "undo stp enable", line == "loopback-detection disable":
			warn("此处显式关闭了环路防护。请确认拓扑是否有冗余链路。")
		case line == "stp enable", line == "loopback-detection enable", strings.HasPrefix(line, "spanning-tree mode "), strings.HasPrefix(line, "stp mode "):
			hasLoopProtection = true
		case strings.HasPrefix(line, "switchport "), strings.HasPrefix(line, "port link-type "):
			switchPort = i + 1
		default:
			if secret, ok := plainPassword(words); ok {
				warn("发现明文口令，应更换口令和存储方式。")
				if len(secret) < 8 || secret == "password" || secret == "admin123" || secret == "12345678" {
					warn("口令过短或过于常见，请更换。")
				}
			}
		}
	}
	if switchPort > 0 && !hasLoopProtection {
		warnings = append(warnings, Warning{switchPort, "这段二层端口配置里未看到环路防护，请核对设备缺省设置和完整配置。"})
	}
	return warnings
}

// Check only known cleartext forms. A hash or ciphertext cannot establish password strength.
func plainPassword(words []string) (string, bool) {
	if len(words) < 2 || words[0] == "no" || words[0] == "undo" {
		return "", false
	}
	for i, word := range words {
		if word != "password" || i+1 >= len(words) {
			continue
		}
		if i != 0 && words[0] != "enable" && words[0] != "username" && words[0] != "local-user" {
			continue
		}
		switch value := words[i+1]; value {
		case "0", "simple":
			if i+2 < len(words) {
				return words[i+2], true
			}
		case "7", "5", "8", "9", "cipher", "hash", "irreversible-cipher", "level", "policy":
		default:
			if i+2 == len(words) {
				return value, true
			}
		}
	}
	return "", false
}
