package scanner

import (
	"context"
	"errors"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
)

type Progress struct {
	Stage  string `json:"stage"`
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Hosts  int    `json:"hosts"`
	Online int    `json:"online"`
}
type batchRun struct {
	ctx  context.Context
	p    plan
	gate *time.Ticker
}

func (b *batchRun) permit() bool {
	select {
	case <-b.ctx.Done():
		return false
	case <-b.gate.C:
		return b.ctx.Err() == nil
	}
}
func (b *batchRun) parallel(n int, f func(int)) {
	var next atomic.Int64
	var wg sync.WaitGroup
	for i := 0; i < min(n, b.p.cfg.Concurrency); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for b.ctx.Err() == nil {
				j := int(next.Add(1)) - 1
				if j >= n {
					return
				}
				f(j)
			}
		}()
	}
	wg.Wait()
}
func refused(e error) bool {
	return errors.Is(e, syscall.ECONNREFUSED) || errors.Is(e, syscall.Errno(10061))
}
func (b *batchRun) discover(t targetHost) string {
	if !b.permit() {
		return ""
	}
	c := ping.Config{Protocol: "icmp", Target: t.ip, Address: t.ip, TimeoutMS: b.p.cfg.TimeoutMS}
	if ping.Probe(b.ctx, c, 1).Status == "success" {
		return "收到 ICMP 应答"
	}
	for _, n := range b.p.discovery {
		if !b.permit() {
			break
		}
		dial := net.Dialer{Timeout: time.Duration(b.p.cfg.TimeoutMS) * time.Millisecond}
		cn, e := dial.DialContext(b.ctx, "tcp", net.JoinHostPort(t.ip, strconv.Itoa(n)))
		if e == nil {
			cn.Close()
			return "TCP " + strconv.Itoa(n) + " 握手成功"
		}
		if refused(e) {
			return "TCP " + strconv.Itoa(n) + " 明确拒绝，地址可达"
		}
	}
	return ""
}
func (b *batchRun) service(t targetHost, port int, udp bool) Service {
	if udp {
		return checkUDP(b.ctx, t.ip, port, time.Duration(b.p.cfg.TimeoutMS)*time.Millisecond)
	}
	proto := "tcp"
	switch port {
	case 80, 8000, 8008, 8080, 8888:
		proto = "http"
	case 443, 8443:
		proto = "https"
	}
	r, e := (ConnectEngine{}).checkAddress(b.ctx, Endpoint{Target: t.name, Port: port, Protocol: proto, TimeoutMS: b.p.cfg.TimeoutMS}, t.ip)
	if e != nil {
		return Service{Port: port, Protocol: "tcp", State: "unknown", Reason: e.Error()}
	}
	return r.Hosts[0].Services[0]
}

type groupKey struct{ proto, state, reason string }

func portRanges(ns []int) string {
	sort.Ints(ns)
	var out strings.Builder
	for i := 0; i < len(ns); {
		j := i + 1
		for j < len(ns) && ns[j] == ns[j-1]+1 {
			j++
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(strconv.Itoa(ns[i]))
		if j-i > 1 {
			out.WriteByte('-')
			out.WriteString(strconv.Itoa(ns[j-1]))
		}
		i = j
	}
	return out.String()
}

// RunBatch scans only the resolved, fixed list in this plan. Probe results are
// evidence. A review can only revisit an address already present in the plan.
func RunBatch(ctx context.Context, c BatchConfig, notify func(Progress)) (Report, error) {
	return RunBatchWithHistory(ctx, c, notify, nil)
}

func RunBatchWithHistory(ctx context.Context, c BatchConfig, notify func(Progress), known KnownOnline) (Report, error) {
	if notify != nil {
		notify(Progress{Stage: "解析目标"})
	}
	p, e := resolvePlan(ctx, c)
	if e != nil {
		return Report{}, e
	}
	r, e := newReport("实时网段与端口扫描")
	if e != nil {
		return r, e
	}
	r.Scope = p.scope()
	start := time.Now()
	run := batchRun{ctx, p, time.NewTicker(time.Duration(p.cfg.IntervalMS) * time.Millisecond)}
	defer run.gate.Stop()
	arp, _ := envcheck.ARP(ctx)
	r.Hosts = make([]Host, len(p.targets))
	for i, t := range p.targets {
		r.Hosts[i] = Host{Address: t.ip, Name: t.name, MAC: arp[t.ip], State: "unknown", Services: []Service{}}
	}
	var mu sync.Mutex
	pr := Progress{Stage: "发现主机", Total: len(p.targets), Hosts: len(p.targets)}
	last := time.Time{}
	publish := func(force bool) {
		if notify != nil && (force || time.Since(last) > 100*time.Millisecond) {
			notify(pr)
			last = time.Now()
		}
	}
	if !p.cfg.NoPing {
		publish(true)
		run.parallel(len(p.targets), func(i int) {
			reason := run.discover(p.targets[i])
			mu.Lock()
			defer mu.Unlock()
			h := &r.Hosts[i]
			h.Discovery = reason
			if reason != "" {
				h.State = "up"
				pr.Online++
			} else {
				h.Discovery = "未收到发现探针答复"
			}
			pr.Done++
			publish(false)
		})
	}
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	if !p.cfg.NoPing {
		// Read again after the first pass: the probes themselves can populate ARP.
		after, _ := envcheck.ARP(ctx)
		reachable := envcheck.ReachableNeighbors(ctx)
		var unanswered []string
		for i := range r.Hosts {
			h := &r.Hosts[i]
			if mac := after[h.Address]; mac != "" {
				h.MAC = mac
			}
			if h.State != "up" {
				unanswered = append(unanswered, h.Address)
				if h.MAC != "" || reachable[h.Address] {
					h.State = "neighbor"
					h.Discovery = "仅见邻居表缓存"
				}
			}
		}
		var previous map[string]bool
		if known != nil && len(unanswered) != 0 {
			previous, e = known(ctx, unanswered)
			if e != nil {
				return Report{}, e
			}
		}
		review := run.slowReview()
		review.reviewMissing(r.Hosts, previous, review.discover, func(done, total, online int) {
			pr.Stage = "慢速复核未响应设备"
			pr.Done, pr.Total = done, total
			pr.Online += online
			publish(done == 0 || done == total)
		})
		if ctx.Err() != nil {
			return Report{}, ctx.Err()
		}
	}
	var indices []int
	for i, h := range r.Hosts {
		if p.cfg.NoPing || h.State == "up" {
			indices = append(indices, i)
		}
	}
	per := len(p.tcp) + len(p.udp)
	pr.Stage = "核验端口"
	pr.Total = len(indices) * per
	pr.Done = 0
	publish(true)
	groups := make([]map[groupKey][]int, len(p.targets))
	aggregate := pr.Total > 20000
	run.parallel(pr.Total, func(job int) {
		if !run.permit() {
			return
		}
		i, k := indices[job/per], job%per
		udp := k >= len(p.tcp)
		var port int
		if udp {
			port = p.udp[k-len(p.tcp)]
		} else {
			port = p.tcp[k]
		}
		service := run.service(p.targets[i], port, udp)
		mu.Lock()
		defer mu.Unlock()
		h := &r.Hosts[i]
		if aggregate && (service.State == "closed" || service.State == "filtered") {
			if groups[i] == nil {
				groups[i] = map[groupKey][]int{}
			}
			key := groupKey{service.Protocol, service.State, service.Reason}
			groups[i][key] = append(groups[i][key], port)
		} else {
			h.Services = append(h.Services, service)
		}
		if (service.State == "open" || service.State == "closed") && h.State != "up" {
			h.State = "up"
			pr.Online++
		}
		pr.Done++
		publish(false)
	})
	if ctx.Err() != nil {
		return Report{}, ctx.Err()
	}
	fresh, _ := envcheck.ARP(ctx)
	gateways := envcheck.Gateways(0)
	for i := range r.Hosts {
		h := &r.Hosts[i]
		if mac := fresh[h.Address]; mac != "" {
			h.MAC = mac
		}
		for k, ns := range groups[i] {
			h.Groups = append(h.Groups, PortGroup{Protocol: k.proto, State: k.state, Reason: k.reason, Ports: portRanges(ns), Count: len(ns)})
		}
		sort.Slice(h.Groups, func(i, j int) bool {
			a, b := h.Groups[i], h.Groups[j]
			return a.Protocol+a.State+a.Reason < b.Protocol+b.State+b.Reason
		})
		sort.Slice(h.Services, func(i, j int) bool {
			a, b := h.Services[i], h.Services[j]
			if a.Port == b.Port {
				return a.Protocol < b.Protocol
			}
			return a.Port < b.Port
		})
		enrich(h)
		if gateways[h.Address] {
			h.Kind = "网关 / 路由器"
		}
	}
	pr.Stage = "读取在线设备名称"
	publish(true)
	run.parallel(len(r.Hosts), func(i int) {
		if r.Hosts[i].State == "up" && run.permit() {
			enrichName(ctx, &r.Hosts[i], !p.skipNetBIOS)
		}
	})
	pr.Stage = "完成"
	publish(true)
	r.ElapsedSeconds = time.Since(start).Seconds()
	return r, ctx.Err()
}
