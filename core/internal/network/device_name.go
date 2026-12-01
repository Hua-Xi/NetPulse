package network

import "strings"

func ServiceName(value string) bool {
	s := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
	return strings.HasPrefix(s, "_") && (strings.HasSuffix(s, "._tcp.local") || strings.HasSuffix(s, "._udp.local"))
}

func CleanDeviceName(value string) string {
	value = strings.TrimSpace(value)
	if ServiceName(value) {
		return ""
	}
	words := strings.Fields(value)
	for i, word := range words {
		if !strings.HasPrefix(strings.ToLower(word), "upnp/") || i+1 >= len(words) {
			continue
		}
		model := words[len(words)-1]
		if name, version, ok := strings.Cut(model, "/"); ok && version != "" && strings.Trim(version, "0123456789.") == "" {
			return name
		}
		return strings.Join(words[i+1:], " ")
	}
	return value
}
