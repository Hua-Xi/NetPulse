package ai

import (
	"net/netip"
	"regexp"

	"strings"
)

// User-authored literal addresses may authorize a short single-host measurement.
// Endpoints learned from tool output or model text are never added.
var addressTokens = regexp.MustCompile(`(?i)\[[0-9a-f:.%_-]+\](?::[0-9]+)?|[0-9a-f:.]*[.:][0-9a-f:.]+(?:%[a-z0-9_-]+)?`)

func explicitTargets(prompt string) []string {
	out := []string{}
	for _, p := range addressTokens.FindAllString(prompt, 64) {
		v := strings.Trim(p, ".,")
		if ep, e := netip.ParseAddrPort(v); e == nil {
			out = append(out, ep.String())
			continue
		}
		s := strings.Trim(v, "[]")
		if _, e := netip.ParseAddr(s); e == nil {
			out = append(out, s)
		}
	}
	return out
}
