package switchcli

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
	Added   int        `json:"added"`
	Removed int        `json:"removed"`
	Lines   []DiffLine `json:"lines"`
}

var confidential = regexp.MustCompile(`(?i)(password|passwd|secret|credential|community|cipher|private[ _-]?key|public-key-code|key-string|pre-shared|shared-key|encrypted-key|authentication-key|privacy-key|auth-password|priv-password|token|snmp-agent (usm-user|community)|snmp-server user|passphrase|^(?:radius|tacacs).*key|^key\s|://[^ ]+@|密码|口令|密钥)`)

func linesOf(s string) []string {
	s = strings.TrimSuffix(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
func redacted(lines []string) []string {
	out := make([]string, len(lines))
	block := false
	for i, s := range lines {
		line := strings.ToLower(strings.TrimSpace(s))
		if strings.Contains(line, "-----begin ") || strings.Contains(line, "public-key-code begin") {
			block = true
		}
		out[i] = s
		if block || confidential.MatchString(line) {
			out[i] = "〔敏感配置已隐藏〕"
		}
		if strings.Contains(line, "-----end ") || strings.Contains(line, "public-key-code end") {
			block = false
		}
	}
	return out
}
func Diff(before, after string) (ConfigDiff, error) {
	r := ConfigDiff{Lines: []DiffLine{}}
	if len(before) > 2<<20 || len(after) > 2<<20 {
		return r, errors.New("单份配置最多 2 MiB")
	}
	a, b := linesOf(before), linesOf(after)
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
	if len(a)+len(b) > 150000 || int64(x-lo+1)*int64(y-lo+1) > 8_000_000 {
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
