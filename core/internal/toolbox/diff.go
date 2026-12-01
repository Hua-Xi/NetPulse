package toolbox

import (
	"errors"
	"regexp"
	"strings"
)

type DiffLine struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Old  int    `json:"old"`
	New  int    `json:"new"`
}
type ConfigDiff struct {
	Added    int        `json:"added"`
	Removed  int        `json:"removed"`
	Warnings []Warning  `json:"warnings"`
	Lines    []DiffLine `json:"lines"`
}

// Only whole known command forms can be displayed verbatim. Arbitrary text and
// values (including key material on continuation lines) never leave the core.
var safeLine = regexp.MustCompile(`(?i)^(?:!?|#|exit|end|quit|return|ip routing|no ip routing|(?:no |undo )?telnet server (?:enable|disable)|transport input (?:ssh|telnet|all)|(?:interface )?(?:gigabitethernet|ethernet|fastethernet|xgigabitethernet|tengigabitethernet|port-channel)\s?[0-9]{1,3}(?:/[0-9]{1,3}){0,3}|(?:no |undo )?shutdown|duplex (?:full|half|auto)|speed (?:10|100|1000|10000|auto)|(?:stp|loopback-detection) (?:enable|disable)|spanning-tree mode (?:mst|pvst|rapid-pvst)|vlan [0-9]{1,4}|switchport (?:access vlan [0-9]{1,4}|mode (?:access|trunk)))$`)

type Warning struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

func linesOf(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
func redacted(lines []string) []string {
	out := make([]string, len(lines))
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if safeLine.MatchString(line) {
			out[i] = line
		} else {
			out[i] = "配置内容已隐藏"
		}
	}
	return out
}
func Diff(before, after string) (ConfigDiff, error) {
	r := ConfigDiff{Lines: []DiffLine{}, Warnings: []Warning{}}
	if len(before) > 49152 || len(after) > 49152 {
		return r, errors.New("单份配置最多 48 KiB")
	}
	a, b := linesOf(before), linesOf(after)
	r.Warnings = auditConfig(b)
	al, bl := redacted(a), redacted(b)
	lo := 0
	for lo < len(a) && lo < len(b) && a[lo] == b[lo] {
		lo++
	}
	x, y := len(a), len(b)
	for x > lo && y > lo && a[x-1] == b[y-1] {
		x--
		y--
	}
	if x == lo && y == lo {
		return r, nil
	}
	if len(a)+len(b) > 150000 || int64(x-lo+1)*int64(y-lo+1) > 2_000_000 {
		return r, errors.New("两份配置差异太大，请缩小对比范围")
	}
	w := y - lo + 1
	dp := make([]uint32, (x-lo+1)*w)
	for i := x - 1; i >= lo; i-- {
		for j := y - 1; j >= lo; j-- {
			k := (i-lo)*w + j - lo
			if a[i] == b[j] {
				dp[k] = dp[k+w+1] + 1
			} else {
				dp[k] = max(dp[k+1], dp[k+w])
			}
		}
	}
	all := []DiffLine{}
	for i := max(0, lo-3); i < lo; i++ {
		all = append(all, DiffLine{"context", al[i], i + 1, i + 1})
	}
	i, j := lo, lo
	for i < x || j < y {
		k := (i-lo)*w + j - lo
		switch {
		case i < x && j < y && a[i] == b[j]:
			all = append(all, DiffLine{"context", al[i], i + 1, j + 1})
			i++
			j++
		case i < x && (j == y || dp[k+w] >= dp[k+1]):
			all = append(all, DiffLine{"delete", al[i], i + 1, 0})
			r.Removed++
			i++
		default:
			all = append(all, DiffLine{"add", bl[j], 0, j + 1})
			r.Added++
			j++
		}
	}
	for n := 0; n < min(3, len(a)-x); n++ {
		all = append(all, DiffLine{"context", al[x+n], x + n + 1, y + n + 1})
	}
	show := make([]bool, len(all))
	for k, l := range all {
		if l.Kind != "context" {
			for n := max(0, k-3); n < min(len(all), k+4); n++ {
				show[n] = true
			}
		}
	}
	skip := false
	for i, l := range all {
		if !show[i] {
			skip = true
			continue
		}
		if skip {
			r.Lines = append(r.Lines, DiffLine{Kind: "gap"})
			skip = false
		}
		r.Lines = append(r.Lines, l)
	}
	return r, nil
}
