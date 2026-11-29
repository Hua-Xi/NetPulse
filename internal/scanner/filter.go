package scanner

import (
	"errors"
	"net/netip"
	"netpulse/internal/probeops"
	"strconv"
	"strings"
)

type Filter struct {
	Targets      string `json:"targets"`
	Exclude      string `json:"exclude"`
	Ports        string `json:"ports"`
	ExcludePorts string `json:"excludePorts"`
}

func hostSet(raw string) (map[string]bool, error) {
	if len(raw) > 64000 {
		return nil, errors.New("地址筛选过长")
	}
	set := map[string]bool{}
	var specs []string
	for _, s := range strings.Fields(strings.ReplaceAll(raw, ",", " ")) {
		if _, e := netip.ParseAddr(s); e == nil || strings.Contains(s, "/") || looksRange(s) {
			specs = append(specs, s)
		} else if validName(s) {
			set[strings.ToLower(s)] = true
		} else {
			return nil, errors.New("地址或域名无效")
		}
	}
	if len(specs) > 0 {
		ips, e := probeops.ParseTargets(strings.Join(specs, "\n"))
		if e != nil {
			return nil, e
		}
		for _, ip := range ips {
			set[ip] = true
		}
	}
	if len(set) > 4096 {
		return nil, errors.New("最多筛选 4096 台主机")
	}
	return set, nil
}
func portSet(raw string) (map[int]bool, error) {
	out := map[int]bool{}
	if len(raw) > 2048 {
		return nil, errors.New("端口列表过长")
	}
	for _, s := range strings.Fields(strings.ReplaceAll(raw, ",", " ")) {
		lo, hi, interval := strings.Cut(s, "-")
		a, e := strconv.Atoi(lo)
		b := a
		if interval && e == nil {
			b, e = strconv.Atoi(hi)
		}
		if e != nil || a < 1 || b < a || b > 65535 {
			return nil, errors.New("端口须在 1–65535 之间")
		}
		for j := a; j <= b; j++ {
			out[j] = true
		}
	}
	return out, nil
}
func (f Filter) Apply(r Report) (Report, error) {
	inc, e := hostSet(f.Targets)
	if e != nil {
		return Report{}, e
	}
	exc, e := hostSet(f.Exclude)
	if e != nil {
		return Report{}, e
	}
	ports, e := portSet(f.Ports)
	if e != nil {
		return Report{}, e
	}
	skip, e := portSet(f.ExcludePorts)
	if e != nil {
		return Report{}, e
	}
	out := r
	out.Hosts = []Host{}
	for _, h := range r.Hosts {
		name := strings.ToLower(h.Name)
		if exc[h.Address] || exc[name] || len(inc) > 0 && !inc[h.Address] && !inc[name] {
			continue
		}
		services := []Service{}
		for _, s := range h.Services {
			if !skip[s.Port] && (len(ports) == 0 || ports[s.Port]) {
				services = append(services, s)
			}
		}
		if len(ports) > 0 || len(skip) > 0 {
			var kept []PortGroup
			for _, g := range h.Groups {
				ns, err := groupPorts(g.Ports)
				if err != nil {
					return Report{}, err
				}
				subset := ns[:0]
				for _, n := range ns {
					if !skip[n] && (len(ports) == 0 || ports[n]) {
						subset = append(subset, n)
					}
				}
				if len(subset) > 0 {
					g.Ports = portRanges(subset)
					g.Count = len(subset)
					kept = append(kept, g)
				}
			}
			h.Groups = kept
		}
		if len(ports) > 0 && len(services) == 0 && len(h.Groups) == 0 {
			continue
		}
		h.Services = services
		out.Hosts = append(out.Hosts, h)
	}
	return out, nil
}

func ImportFilter(preset string, f Filter, r Report) (Report, error) {
	switch preset {
	case "", "inventory", "tcp":
	case "camera":
		var err error
		r, err = (Filter{Ports: "80,443,554,8000,8080,37777,34567,161,22,23"}).Apply(r)
		if err != nil {
			return Report{}, err
		}
	case "hosts":
	default:
		return Report{}, errors.New("导入视图支持 inventory、camera 或 hosts")
	}
	out, err := f.Apply(r)
	if err == nil && preset == "hosts" {
		for i := range out.Hosts {
			out.Hosts[i].Services = []Service{}
			out.Hosts[i].Groups = nil
		}
	}
	return out, err
}

// Generated groups are strictly ordered and nonoverlapping. Bound expansion so
// a repeated range in an imported XML cannot multiply CPU or memory usage.
func groupPorts(raw string) ([]int, error) { return decodeGroup(raw, 65535) }
func decodeGroup(raw string, limit int) ([]int, error) {
	var ns []int
	prev := 0
	for _, field := range strings.Split(raw, ",") {
		a, b, ok := strings.Cut(field, "-")
		lo, e := strconv.Atoi(a)
		if e != nil || lo <= prev || lo > 65535 {
			return nil, errors.New("端口分组无效")
		}
		hi := lo
		if ok {
			hi, e = strconv.Atoi(b)
			if e != nil || hi < lo || hi > 65535 {
				return nil, errors.New("端口分组范围无效")
			}
		}
		if hi-lo+1 > limit-len(ns) {
			return nil, errors.New("分组端口数超过声明值")
		}
		for n := lo; n <= hi; n++ {
			ns = append(ns, n)
		}
		prev = hi
	}
	return ns, nil
}
