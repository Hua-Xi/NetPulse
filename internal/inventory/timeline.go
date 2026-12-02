package inventory

import (
	"context"
	"net/netip"
	"netpulse/internal/scanner"
	"sort"
	"strconv"
	"strings"
	"time"
)

type TimelineEntry struct {
	ID      string   `json:"id"`
	Time    string   `json:"time"`
	Scope   string   `json:"scope"`
	Before  string   `json:"before"`
	Note    string   `json:"note"`
	Changes []Change `json:"changes"`
}

func effectiveScope(r scanner.Report) string {
	if r.Scope != "" {
		return r.Scope
	}
	if len(r.Hosts) == 1 {
		if ip, e := netip.ParseAddr(r.Hosts[0].Address); e == nil {
			return ip.Unmap().String()
		}
	}
	return ""
}
func TimelinePair(old, now scanner.Report, trusted map[string]bool) TimelineEntry {
	t := TimelineEntry{ID: now.ID, Time: now.Time, Scope: effectiveScope(now), Changes: []Change{}}
	if old.ID == "" || t.Scope == "" || effectiveScope(old) != t.Scope || old.Source != now.Source || old.ID == now.ID {
		t.Note = "没有同范围的上一次扫描，留作下次对照"
		return t
	}
	if a, e := time.Parse(time.RFC3339Nano, old.Time); e == nil {
		if b, e := time.Parse(time.RFC3339Nano, now.Time); e == nil && a.After(b) {
			t.Note = "上次记录时间晚于本次，无法对照"
			return t
		}
	}
	t.Before = old.ID
	for _, c := range Changes(old, now, trusted).Changes {
		switch c.Kind {
		case "新增设备":
			if c.Alert {
				c.Kind = "新增陌生设备"
			} else {
				c.Kind = "已信任设备上线"
			}
		case "疑似离线":
			c.Detail = "上次在线，这次没收到回应；设备可能休眠或暂时离网"
		case "离线设备":
			c.Detail = "上次在线，这次扫描记录为离线"
		case "MAC 变更", "疑似休眠/抖动", "恢复在线":
		case "新观察到开放端口":
			var ports []string
			for _, port := range strings.Split(c.Detail, ", ") {
				var n int
				proto := ""
				if p, q, ok := strings.Cut(port, "/"); ok {
					n, _ = strconv.Atoi(p)
					proto = q
				}
				if risky(endpoint{n, proto}) {
					ports = append(ports, port)
				}
			}
			if len(ports) == 0 {
				continue
			}
			c.Kind = "新观察到高危端口"
			c.Detail = strings.Join(ports, ", ") + "；也可能是上次没有检查这些端口"
		default:
			continue
		}
		t.Changes = append(t.Changes, c)
	}
	if len(t.Changes) == 0 {
		t.Note = "与同范围上次扫描相比，没有发现新的设备或端口变化"
	}
	return t
}
func BuildTimeline(ctx context.Context, reports []scanner.Report, trusted map[string]bool) ([]TimelineEntry, error) {
	ordered := append([]scanner.Report(nil), reports...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, ea := time.Parse(time.RFC3339Nano, ordered[i].Time)
		b, eb := time.Parse(time.RFC3339Nano, ordered[j].Time)
		if ea == nil && eb == nil {
			if a.Equal(b) {
				return ordered[i].ID < ordered[j].ID
			}
			return a.Before(b)
		}
		if (ea == nil) != (eb == nil) {
			return ea != nil
		}
		return ordered[i].Time < ordered[j].Time
	})
	type key struct{ source, scope string }
	last := map[key]scanner.Report{}
	out := make([]TimelineEntry, len(ordered))
	for i, r := range ordered {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		k := key{r.Source, effectiveScope(r)}
		out[len(out)-1-i] = TimelinePair(last[k], r, trusted)
		last[k] = r
	}
	return out, nil
}
