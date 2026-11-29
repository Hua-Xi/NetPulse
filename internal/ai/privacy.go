package ai

import (
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// Separate URL delimiters and IPv4 ports from addresses. Parse candidates with
// netip so arbitrary colon-separated identifiers are never treated as IPs.
var candidates = regexp.MustCompile(`(?i)[0-9a-f:.]*[.:][0-9a-f:.]+(?:%[a-z0-9_-]+)?`)
var placeholders = regexp.MustCompile(`(?:HOST_[0-9]+|GATEWAY(?:_[0-9]+)?|LITERAL_[0-9]+)`)
var benchmark = netip.MustParsePrefix("198.18.0.0/15")
var shared = netip.MustParsePrefix("100.64.0.0/10")

type Masker struct {
	forward, reverse map[string]string
	gateways         map[netip.Addr]bool
	serial           int
}

func NewMasker(gateways []string) *Masker {
	m := &Masker{forward: map[string]string{}, reverse: map[string]string{}, gateways: map[netip.Addr]bool{}}
	for _, s := range gateways {
		if a, e := netip.ParseAddr(s); e == nil {
			m.gateways[a.Unmap()] = true
		}
	}
	return m
}
func (m *Masker) alias(s, kind string) string {
	if key, ok := m.forward[s]; ok {
		return key
	}
	m.serial++
	key := kind + "_" + strconv.Itoa(m.serial)
	if kind == "GATEWAY" && m.reverse["GATEWAY"] == "" {
		key = "GATEWAY"
	}
	m.forward[s] = key
	m.reverse[key] = s
	return key
}
func (m *Masker) Mask(s string) string {
	s = placeholders.ReplaceAllStringFunc(s, func(s string) string { return m.alias(s, "LITERAL") })
	return m.maskAddresses(s)
}

var ipv4Text = regexp.MustCompile(`(?:[0-9]{1,3}\.){3}[0-9]{1,3}`)

func (m *Masker) maskedIP(raw string) string {
	a, err := netip.ParseAddr(raw)
	if err != nil {
		return raw
	}
	a = a.Unmap()
	if !(a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || benchmark.Contains(a) || shared.Contains(a) || m.gateways[a]) {
		return raw
	}
	kind := "HOST"
	if m.gateways[a] {
		kind = "GATEWAY"
	}
	return m.alias(raw, kind)
}
func (m *Masker) maskAddresses(s string) string {
	var out strings.Builder
	prev := 0
	for _, span := range candidates.FindAllStringIndex(s, -1) {
		start, end := span[0], span[1]
		// A colon after a word can attach a hex suffix of that word to an IPv6 address.
		if start > 0 && ((s[start-1] >= 'g' && s[start-1] <= 'z') || (s[start-1] >= 'G' && s[start-1] <= 'Z')) {
			if i := strings.IndexByte(s[start:end], ':'); i >= 0 && !strings.Contains(s[start:start+i], ".") {
				start += i + 1
			}
		}
		out.WriteString(s[prev:start])
		token := s[start:end]
		ip := strings.TrimRight(token, ".")
		if _, err := netip.ParseAddr(ip); err == nil {
			out.WriteString(m.maskedIP(ip))
			out.WriteString(token[len(ip):])
		} else {
			// Accept an ASCII label separator immediately before an IPv6 literal.
			if len(ip) > 1 && ip[0] == ':' && m.maskedIP(ip[1:]) != ip[1:] {
				out.WriteString(":" + m.maskedIP(ip[1:]) + token[len(ip):])
			} else {
				out.WriteString(ipv4Text.ReplaceAllStringFunc(token, m.maskedIP))
			}
		}
		prev = end
	}
	out.WriteString(s[prev:])
	return out.String()
}
func (m *Masker) Restore(s string) string {
	return placeholders.ReplaceAllStringFunc(s, func(token string) string {
		if original, ok := m.reverse[token]; ok {
			return original
		}
		return token
	})
}
