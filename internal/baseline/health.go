package baseline

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/monitor"
	"netpulse/internal/netcard"
	"netpulse/internal/ping"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Reading struct {
	IP     string  `json:"ip"`
	Status string  `json:"status"`
	MS     float64 `json:"ms"`
}

func Measure(ctx context.Context, ips []string, limit int) ([]Reading, error) {
	if len(ips) > limit {
		return nil, errors.New("目标数量超限")
	}
	seen := map[string]bool{}
	out := []Reading{}
	for _, s := range ips {
		ip, e := netip.ParseAddr(strings.TrimSpace(s))
		if e != nil || ip.IsMulticast() || ip.IsUnspecified() {
			return nil, errors.New("请输入有效的单播 IP")
		}
		if !seen[ip.String()] {
			seen[ip.String()] = true
			out = append(out, Reading{IP: ip.String()})
		}
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(4, len(out)); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				p := ping.Probe(ctx, ping.Config{Target: out[i].IP, Protocol: "icmp", Count: 1, TimeoutMS: 700}, 1)
				out[i].Status = p.Status
				out[i].MS = p.RTTMs
			}
		}()
	}
	for i := range out {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return out, ctx.Err()
}

// Capture three rounds to reduce the effect of a single outlier on the baseline.
func sampleTargets(ctx context.Context, ips []string) ([]Reading, error) {
	var result []Reading
	values := map[string][]float64{}
	for i := 0; i < 3; i++ {
		round, e := Measure(ctx, ips, 8)
		if e != nil {
			return nil, e
		}
		result = round
		for _, r := range round {
			if r.Status == "success" {
				values[r.IP] = append(values[r.IP], r.MS)
			}
		}
	}
	for i, r := range result {
		v := values[r.IP]
		if len(v) > 0 {
			sort.Float64s(v)
			median := v[len(v)/2]
			if len(v) == 2 {
				median = (v[0] + v[1]) / 2
			}
			result[i].MS = math.Round(median*100) / 100
			result[i].Status = fmt.Sprintf("响应 %d/3", len(v))
		} else {
			result[i].Status = "无响应 0/3 · " + r.Status
		}
	}
	return result, nil
}

type Snapshot struct {
	Time    string            `json:"time"`
	Facts   map[string]string `json:"facts"`
	Latency []Reading         `json:"latency"`
	Scan    string            `json:"scan"`
}
type Item struct {
	Key    string `json:"key"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type Diff struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Items  []Item `json:"items"`
}

func Capture(ctx context.Context, s *storage.Store, ips []string) (Snapshot, error) {
	v := Snapshot{Time: time.Now().UTC().Format(time.RFC3339Nano), Facts: map[string]string{}}
	inv, e := (netcard.WindowsExecutor{}).Inspect(ctx)
	if e != nil {
		return v, e
	}
	gw, n, ge := monitor.DefaultGateway(inv)
	if ge == nil {
		if len(ips) == 0 {
			ips = []string{gw}
		}
		v.Facts["默认网关"] = gw
		arp, e := envcheck.ARPForInterface(ctx, n.Index)
		if e != nil {
			return v, e
		}
		v.Facts["网关 MAC"] = arp[gw]
		if v.Facts["网关 MAC"] == "" {
			v.Facts["网关 MAC"] = "本次无邻居缓存"
		}
	}
	grouped := map[string][]string{}
	for _, r := range inv.Routes {
		k := fmt.Sprintf("路由 %s · 网卡 %d", r.Destination, r.Index)
		grouped[k] = append(grouped[k], fmt.Sprintf("%s · Metric %d + %d · %s", r.NextHop, r.Metric, r.InterfaceMetric, r.Protocol))
	}
	for k, vs := range grouped {
		sort.Strings(vs)
		v.Facts[k] = strings.Join(vs, " / ")
	}
	assets, e := s.Assets(ctx)
	if e != nil {
		return v, e
	}
	for _, a := range assets {
		v.Facts["资产 "+a.Key] = strings.TrimSpace(a.Last.Address + " " + a.Last.MAC + " " + a.Name)
		ports(v.Facts, "归档端口 ", a.Last)
	}
	scans, e := s.RecentScans(ctx, 100)
	if e != nil {
		return v, e
	}
	for _, ref := range scans {
		if ref.Source == "工程宝二层发现" {
			continue
		}
		r, e := s.Scan(ctx, ref.ID)
		if e != nil {
			return v, e
		}
		v.Scan = r.Time
		v.Facts["端口扫描覆盖范围"] = r.Source + " / " + r.Scope
		for _, h := range r.Hosts {
			if h.State == "up" {
				v.Facts["扫描资产 "+h.Address] = strings.TrimSpace(h.MAC + " " + h.Name)
				ports(v.Facts, "扫描端口 ", h)
			}
		}
		break
	}
	v.Latency, e = sampleTargets(ctx, ips)
	return v, e
}
func ports(f map[string]string, prefix string, h scanner.Host) {
	for _, p := range h.Services {
		if p.State == "open" {
			f[prefix+h.Address+" "+p.Protocol+"/"+strconv.Itoa(p.Port)] = "开放"
		}
	}
}
func Compare(a, b Snapshot) Diff {
	d := Diff{Before: a.Time, After: b.Time, Items: []Item{}}
	keys := map[string]bool{}
	for k := range a.Facts {
		keys[k] = true
	}
	for k := range b.Facts {
		keys[k] = true
	}
	for k := range keys {
		x, xok := a.Facts[k]
		y, yok := b.Facts[k]
		if !xok {
			x = "未记录"
		}
		if !yok {
			y = "未记录"
		}
		if x != y {
			d.Items = append(d.Items, Item{k, x, y})
		}
	}
	old := map[string]Reading{}
	for _, r := range a.Latency {
		old[r.IP] = r
	}
	for _, r := range b.Latency {
		v, ok := old[r.IP]
		if !ok || v.Status != r.Status || math.Round(v.MS*100) != math.Round(r.MS*100) {
			d.Items = append(d.Items, Item{"核心延迟 " + r.IP, fmt.Sprintf("%s %.2f ms", v.Status, v.MS), fmt.Sprintf("%s %.2f ms", r.Status, r.MS)})
		}
		delete(old, r.IP)
	}
	for _, r := range old {
		d.Items = append(d.Items, Item{"核心延迟 " + r.IP, r.Status, "未测"})
	}
	sort.Slice(d.Items, func(i, j int) bool { return d.Items[i].Key < d.Items[j].Key })
	return d
}
func Verify(ctx context.Context, s *storage.Store) (Diff, error) {
	var a Snapshot
	if e := s.Document(ctx, "health", "current", &a); e != nil {
		return Diff{}, e
	}
	var ips []string
	for _, r := range a.Latency {
		ips = append(ips, r.IP)
	}
	b, e := Capture(ctx, s, ips)
	if e != nil {
		return Diff{}, e
	}
	return Compare(a, b), nil
}
