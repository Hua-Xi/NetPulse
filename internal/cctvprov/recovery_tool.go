package cctvprov

import "strings"

func toolName(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	n = strings.TrimSuffix(n, ".exe")
	n = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(n)
	switch n {
	case "sadp", "sadptool":
		return "SADP"
	case "hitoolsdelivery", "海康威视交付助手", "海康交付助手":
		return "HiTools Delivery"
	}
	return ""
}
func toolPublisher(simpleName string) bool {
	n := strings.NewReplacer(" ", "", ",", "", ".", "").Replace(strings.ToLower(simpleName))
	return n == "hangzhouhikvisiondigitaltechnologycoltd" || n == "hikvisiondigitaltechnologycoltd" || n == "杭州海康威视数字技术股份有限公司"
}
func displayIconPath(raw string) string {
	value := strings.TrimSpace(raw)
	if head, rest, ok := strings.Cut(value, `"`); ok && head == "" {
		p, tail, closed := strings.Cut(rest, `"`)
		if !closed {
			return ""
		}
		if tail != "" && !strings.HasPrefix(strings.TrimSpace(tail), ",") {
			return ""
		}
		return p
	}
	if i := strings.LastIndex(value, ","); i >= 0 {
		value = value[:i]
	}
	return strings.TrimSpace(value)
}
