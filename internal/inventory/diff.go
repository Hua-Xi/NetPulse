package inventory

import (
	"net"
	"net/netip"
	"netpulse/internal/scanner"
	"sort"
	"strconv"
	"strings"
)

type Asset struct {
	Serial     string        `json:"serial,omitempty"`
	Model      string        `json:"model,omitempty"`
	Spot       string        `json:"spot,omitempty"`
	NetworkKey string        `json:"networkKey,omitempty"`
	Key        string        `json:"key"`
	Name       string        `json:"name"`
	Area       string        `json:"area"`
	Tags       string        `json:"tags"`
	Trusted    bool          `json:"trusted"`
	Last       scanner.Host  `json:"last"`
	Baseline   *scanner.Host `json:"baseline,omitempty"`
	Seen       string        `json:"seen"`
}
type Edit struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Area       string `json:"area"`
	Tags       string `json:"tags"`
	Trusted    bool   `json:"trusted"`
	Rebaseline bool   `json:"rebaseline"`
}

func Key(h scanner.Host) string {
	if m, e := net.ParseMAC(h.MAC); e == nil && len(m) == 6 && m[0]&1 == 0 && m.String() != "00:00:00:00:00:00" {
		return "mac/" + m.String()
	}
	if a, e := netip.ParseAddr(h.Address); e == nil {
		return "ip/" + a.Unmap().String()
	}
	return ""
}

type Change struct {
	Kind   string `json:"kind"`
	IP     string `json:"ip"`
	Detail string `json:"detail"`
	Alert  bool   `json:"alert"`
}
type Diff struct {
	Before  string   `json:"before"`
	After   string   `json:"after"`
	At      string   `json:"at"`
	Changes []Change `json:"changes"`
}
type endpoint struct {
	n int
	p string
}

func services(h scanner.Host) map[endpoint]string {
	m := map[endpoint]string{}
	for _, s := range h.Services {
		m[endpoint{s.Port, s.Protocol}] = s.State
	}
	return m
}
func grouped(h scanner.Host, k endpoint) string {
	for _, g := range h.Groups {
		if g.Protocol != k.p {
			continue
		}
		for _, s := range strings.Split(g.Ports, ",") {
			lo, hi, ok := strings.Cut(s, "-")
			a, _ := strconv.Atoi(lo)
			b := a
			if ok {
				b, _ = strconv.Atoi(hi)
			}
			if k.n >= a && k.n <= b {
				return g.State
			}
		}
	}
	return ""
}
func risky(k endpoint) bool {
	switch k.n {
	case 21, 22, 23, 135, 139, 445, 3389, 5900, 6379, 27017:
		return true
	case 161:
		return k.p == "udp"
	}
	return false
}
func Changes(old, now scanner.Report, trusted map[string]bool) Diff {
	d := Diff{Before: old.ID, After: now.ID, At: now.Time, Changes: []Change{}}
	byIP := map[string]scanner.Host{}
	byMAC := map[string]scanner.Host{}
	for _, h := range old.Hosts {
		byIP[h.Address] = h
		if k := Key(h); strings.HasPrefix(k, "mac/") {
			byMAC[k] = h
		}
	}
	seenIP := map[string]bool{}
	seenKey := map[string]bool{}
	for _, h := range now.Hosts {
		seenIP[h.Address] = true
		seenKey[Key(h)] = true
		add := func(kind, msg string, alert bool) { d.Changes = append(d.Changes, Change{kind, h.Address, msg, alert}) }
		prev, found := byIP[h.Address]
		k := Key(h)
		if h.State != "up" {
			if h.State == "flapping" && prev.State != "flapping" {
				add("疑似休眠/抖动", "已知设备两次慢速复核均未响应", false)
			}
			if found && (prev.State == "up" || prev.State == "flapping") {
				if h.State == "down" {
					add("离线设备", "本次报告明确标为离线", false)
				} else if h.State == "unknown" {
					add("疑似离线", "上次在线，本次未取得可达证据", false)
				}
			}
			continue
		}
		moved := false
		if peer, ok := byMAC[k]; ok && peer.Address != h.Address {
			add("IP 变更", peer.Address+" → "+h.Address+" · "+h.MAC, true)
			if !found {
				prev = peer
				found = true
			}
			moved = true
		}
		if found && Key(prev) != k && strings.HasPrefix(Key(prev), "mac/") && strings.HasPrefix(k, "mac/") {
			add("MAC 变更", prev.MAC+" → "+h.MAC+"，疑似换机或地址冲突", true)
		}
		if found && prev.State == "flapping" && !moved && (prev.MAC == "" || h.MAC == "" || strings.EqualFold(prev.MAC, h.MAC)) {
			add("恢复在线", "上次复核未响应，本次已取得可达证据", false)
		} else if !found || prev.State != "up" && !moved {
			add("新增设备", "首次在对照范围内观察到在线", !trusted[k])
		}
		before, after := services(prev), services(h)
		var opened, closed []string
		alarm := false
		for key, state := range after {
			if state == "open" && before[key] != "open" {
				opened = append(opened, strconv.Itoa(key.n)+"/"+key.p)
				alarm = alarm || risky(key)
			}
		}
		for key, state := range before {
			if state != "open" {
				continue
			}
			s := after[key]
			if s == "" {
				s = grouped(h, key)
			}
			if s == "closed" {
				closed = append(closed, strconv.Itoa(key.n)+"/"+key.p)
			}
		}
		if len(opened) > 0 {
			sort.Strings(opened)
			add("新观察到开放端口", strings.Join(opened, ", "), alarm)
		}
		if len(closed) > 0 {
			sort.Strings(closed)
			add("已关闭端口", strings.Join(closed, ", "), false)
		}
	}
	if old.ID != "trusted" {
		for _, h := range old.Hosts {
			if h.State != "up" || seenIP[h.Address] || seenKey[Key(h)] {
				continue
			}
			if now.Scope != "" && now.Scope == old.Scope {
				d.Changes = append(d.Changes, Change{"疑似离线", h.Address, "相同扫描范围内本次未见，需现场复核", false})
			} else if now.Scope == "" || old.Scope == "" {
				d.Changes = append(d.Changes, Change{"本次未见", h.Address, "报告缺少该地址，未证实离线", false})
			}
		}
	}
	return d
}
