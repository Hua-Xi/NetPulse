// Package baseline builds portable site observations from existing inventory.
package baseline

import (
	"sort"
	"strings"

	"netpulse.mobile/internal/site"
)

type Difference struct {
	Kind   string `json:"kind"`
	Before string `json:"before"`
	After  string `json:"after"`
	IP     string `json:"ip,omitempty"`
}

const flappingDifference = "疑似休眠/抖动"

func label(d site.Device) string {
	return strings.TrimSpace(strings.Join([]string{d.IP, d.MAC, d.Name}, " "))
}
func Compare(before, after site.Scan) []Difference {
	// Match unique hardware addresses first. Shared MACs must never fabricate a move.
	type index struct {
		byIP  map[string]site.Device
		byMAC map[string][]site.Device
	}
	build := func(ds []site.Device) index {
		r := index{map[string]site.Device{}, map[string][]site.Device{}}
		for _, d := range ds {
			r.byIP[d.IP] = d
		}
		for _, d := range r.byIP {
			if m := site.UnicastMAC(d.MAC); d.SeenOnline() && m != "" {
				r.byMAC[m] = append(r.byMAC[m], d)
			}
		}
		return r
	}
	a, b := build(before.Devices), build(after.Devices)
	pairedBefore, pairedAfter := map[string]bool{}, map[string]bool{}
	out := []Difference{}
	record := func(kind, old, new string) {
		out = append(out, Difference{Kind: kind, Before: old, After: new})
	}
	recordFlapping := func(old, new site.Device) {
		out = append(out, Difference{Kind: flappingDifference, Before: label(old), After: label(new), IP: new.IP})
	}
	for m, ds := range a.byMAC {
		if len(ds) == 1 && len(b.byMAC[m]) == 1 {
			old, new := ds[0], b.byMAC[m][0]
			if old.IP != new.IP {
				record("IP 变更", label(old), label(new))
			}
			pairedBefore[old.IP] = true
			pairedAfter[new.IP] = true
		}
	}
	for ip, old := range a.byIP {
		wasFlapping := strings.EqualFold(old.State, "flapping")
		if pairedBefore[ip] || (!old.SeenOnline() && !wasFlapping) {
			continue
		}
		new, exists := b.byIP[ip]
		if pairedAfter[ip] {
			exists = false
		}
		if exists && new.SeenOnline() {
			if wasFlapping {
				record("恢复在线", label(old), label(new))
			}
			if m, n := site.UnicastMAC(old.MAC), site.UnicastMAC(new.MAC); m != "" && n != "" && m != n {
				record("MAC 变更", label(old), label(new))
			}
			pairedAfter[ip] = true
			continue
		}
		kind := "本次未观测"
		afterLabel := "未覆盖或未发现"
		if exists {
			afterLabel = new.IP + " · " + new.State
			switch strings.ToLower(new.State) {
			case "down", "offline", "离线":
				kind = "离线"
			case "flapping":
				pairedAfter[ip] = true
				if !wasFlapping {
					recordFlapping(old, new)
				}
				continue
			default:
				kind = "本次未响应"
			}
		}
		record(kind, label(old), afterLabel)
	}
	for ip, d := range b.byIP {
		if pairedAfter[ip] {
			continue
		}
		if d.SeenOnline() {
			record("新增", "", label(d))
		} else if strings.EqualFold(d.State, "flapping") {
			recordFlapping(a.byIP[ip], d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Before != b.Before {
			return a.Before < b.Before
		}
		return a.After < b.After
	})
	return out
}
