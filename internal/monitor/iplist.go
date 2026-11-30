package monitor

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
)

// ParseIPs accepts individual IPs and inclusive IPv4 last-octet ranges.
func ParseIPs(text string) ([]Target, error) {
	if len(text) > 96*1024 {
		return nil, fmt.Errorf("粘贴内容太长")
	}
	var targets []Target
	seen := map[netip.Addr]bool{}
	for _, word := range strings.FieldsFunc(strings.TrimPrefix(text, "\ufeff"), func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == '，' }) {
		first, tail, ranged := strings.Cut(word, "-")
		start, err := netip.ParseAddr(first)
		if err != nil || start.Zone() != "" {
			return nil, fmt.Errorf("地址格式不对：%s", word)
		}
		start = start.Unmap()
		end := start
		if ranged {
			n, err := strconv.ParseUint(tail, 10, 8)
			if !start.Is4() || err != nil {
				return nil, fmt.Errorf("末位范围不对：%s", word)
			}
			b := start.As4()
			if int(n) < int(b[3]) || int(n)-int(b[3])+1 > MaxTargets {
				return nil, fmt.Errorf("请按升序填写，每次最多 24 台：%s", word)
			}
			b[3] = byte(n)
			end = netip.AddrFrom4(b)
		}
		for a := start; ; a = a.Next() {
			if !seen[a] {
				seen[a] = true
				targets = append(targets, Target{IP: a.String()})
				if len(targets) > MaxTargets {
					return nil, fmt.Errorf("一次最多监控 24 台")
				}
			}
			if a == end {
				break
			}
		}
	}
	w, err := (Workspace{Name: "批量长 Ping", Targets: targets}).Normalize()
	if err != nil {
		return nil, err
	}
	return w.Targets, nil
}

type TargetTotals struct {
	Sent        int64   `json:"sent"`
	Lost        int64   `json:"lost"`
	CurrentMs   float64 `json:"currentMs"`
	AverageMs   float64 `json:"averageMs"`
	LossPercent float64 `json:"lossPercent"`
	LastDown    int64   `json:"lastDown"`
	RecentLoss  bool    `json:"recentLoss"`
	totalMs     float64
	down        bool
}

func accumulate(totals []TargetTotals, frame Frame) {
	for _, r := range frame.Readings {
		if r.Label != "主探测" || len(r.values) == 0 {
			continue
		}
		t := &totals[r.Target]
		t.RecentLoss = false
		for _, ms := range r.values {
			t.Sent++
			t.CurrentMs = round(ms)
			if ms < 0 {
				t.Lost++
				t.RecentLoss = true
				if !t.down {
					t.LastDown = frame.Time
				}
				t.down = true
			} else {
				t.totalMs += ms
				t.down = false
			}
		}
		if received := t.Sent - t.Lost; received > 0 {
			t.AverageMs = round(t.totalMs / float64(received))
		}
		t.LossPercent = round(100 * float64(t.Lost) / float64(t.Sent))
	}
}
