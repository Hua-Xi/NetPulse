package scanner

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed tcp_rank.txt
var rankedText string

var rankedTCP = func() []int {
	var out []int
	for _, v := range strings.Fields(rankedText) {
		n, err := strconv.Atoi(v)
		if err != nil {
			panic(err)
		}
		out = append(out, n)
	}
	return out
}()
var cameraPorts = []int{22, 23, 80, 161, 443, 554, 3389, 8000, 8080, 8443, 34567, 37777}
var udpPorts = []int{53, 123, 161, 500}

type BatchConfig struct {
	Targets      string `json:"targets"`
	Exclude      string `json:"exclude"`
	Ports        string `json:"ports"`
	ExcludePorts string `json:"excludePorts"`
	Preset       string `json:"preset"`
	Speed        int    `json:"speed"`
	Concurrency  int    `json:"concurrency"`
	TimeoutMS    int    `json:"timeoutMs"`
	IntervalMS   int    `json:"intervalMs"`
	UDP          bool   `json:"udp"`
	NoPing       bool   `json:"noPing"`
}
type targetHost struct{ ip, name string }
type plan struct {
	skipNetBIOS         bool
	cfg                 BatchConfig
	targets             []targetHost
	tcp, udp, discovery []int
}
type lookupFunc func(context.Context, string, string) ([]netip.Addr, error)

func resolvedSet(ctx context.Context, set map[string]bool, limit int, lookup lookupFunc) (map[string]string, error) {
	out := make(map[string]string)
	names := make([]string, 0, len(set))
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		addr, e := netip.ParseAddr(name)
		var ips []netip.Addr
		if e == nil {
			ips = []netip.Addr{addr}
		} else {
			if _, e := (Endpoint{Target: name, Port: 1}).Normalize(); e != nil {
				return nil, e
			}
			c, cancel := context.WithTimeout(ctx, 3*time.Second)
			ips, e = lookup(c, "ip", name)
			cancel()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if e != nil || len(ips) == 0 {
				return nil, fmt.Errorf("域名 %s 未解析到地址", name)
			}
		}
		for _, ip := range ips {
			ip = ip.Unmap()
			if !ip.IsValid() || ip.IsMulticast() || ip.IsUnspecified() || ip == netip.MustParseAddr("255.255.255.255") {
				return nil, errors.New("目标须为有效单播地址")
			}
			key := ip.String()
			if old := out[key]; old == "" || old == key {
				out[key] = name
			}
			if len(out) > limit {
				return nil, fmt.Errorf("解析后目标超过 %d 台", limit)
			}
		}
	}
	return out, nil
}
func prepare(ctx context.Context, c BatchConfig, lookup lookupFunc) (plan, error) {
	var p plan
	if c.Speed == 0 {
		c.Speed = 2
	}
	if c.Speed < 1 || c.Speed > 4 {
		return p, errors.New("速度档位为 T1–T4")
	}
	timing := [4][3]int{{2, 1500, 100}, {8, 900, 30}, {24, 700, 12}, {48, 500, 5}}[c.Speed-1]
	if c.Concurrency == 0 {
		c.Concurrency = timing[0]
	}
	if c.TimeoutMS == 0 {
		c.TimeoutMS = timing[1]
	}
	if c.IntervalMS == 0 {
		c.IntervalMS = timing[2]
	}
	if c.Concurrency < 1 || c.Concurrency > 64 || c.TimeoutMS < 100 || c.TimeoutMS > 5000 || c.IntervalMS < 1 || c.IntervalMS > 60000 {
		return p, errors.New("并发 1–64，超时 100–5000ms，发包间隔 1–60000ms")
	}
	if c.Preset == "" {
		c.Preset = "top100"
	}
	var defaults []int
	switch c.Preset {
	case "top100", "no_ping":
		defaults = rankedTCP[:100]
	case "top1000":
		defaults = rankedTCP
	case "camera":
		defaults = cameraPorts
	case "hosts":
		if c.NoPing || c.UDP || strings.TrimSpace(c.Ports) != "" {
			return p, errors.New("仅发现主机时请关闭跳过发现、UDP 和自定义服务端口")
		}
	default:
		return p, errors.New("未知实时扫描预设")
	}
	if c.Preset == "no_ping" {
		c.NoPing = true
	}
	inc, e := portSet(c.Ports)
	if e != nil {
		return p, e
	}
	exc, e := portSet(c.ExcludePorts)
	if e != nil {
		return p, e
	}
	p.skipNetBIOS = exc[137]
	explicit := len(inc) > 0
	if !explicit {
		for _, n := range defaults {
			inc[n] = true
		}
	}
	for n := range inc {
		if !exc[n] {
			p.tcp = append(p.tcp, n)
		}
	}
	sort.Ints(p.tcp)
	if c.UDP {
		for _, n := range udpPorts {
			if !exc[n] && (!explicit || inc[n]) {
				p.udp = append(p.udp, n)
			}
		}
	}
	if c.Preset != "hosts" && len(p.tcp)+len(p.udp) == 0 {
		return p, errors.New("没有可扫描的端口")
	}
	for _, n := range []int{443, 80, 22} {
		if !exc[n] {
			p.discovery = append(p.discovery, n)
		}
	}
	wanted, e := hostSet(c.Targets)
	if e != nil || len(wanted) == 0 {
		if e != nil {
			return p, e
		}
		return p, errors.New("请填写至少一个目标")
	}
	omit, e := hostSet(c.Exclude)
	if e != nil {
		return p, e
	}
	for k := range omit {
		delete(wanted, k)
	}
	skip, e := resolvedSet(ctx, omit, 4096, lookup)
	if e != nil {
		return p, e
	}
	hosts, e := resolvedSet(ctx, wanted, 4096, lookup)
	if e != nil {
		return p, e
	}
	for ip, name := range hosts {
		if _, ok := skip[ip]; !ok {
			p.targets = append(p.targets, targetHost{ip, name})
		}
	}
	if len(p.targets) == 0 {
		return p, errors.New("排除后没有目标")
	}
	sort.Slice(p.targets, func(i, j int) bool {
		return netip.MustParseAddr(p.targets[i].ip).Less(netip.MustParseAddr(p.targets[j].ip))
	})
	p.cfg = c
	return p, nil
}
func resolvePlan(ctx context.Context, c BatchConfig) (plan, error) {
	return prepare(ctx, c, net.DefaultResolver.LookupNetIP)
}

// A delegated check can only re-run the exact literal addresses and common
// TCP ports selected by the operator. Resolving at selection pins DNS answers.
func AISelection(ctx context.Context, c BatchConfig) (BatchConfig, error) {
	p, e := resolvePlan(ctx, c)
	if e != nil {
		return c, e
	}
	if len(p.targets) > 16 || len(p.udp) > 0 || c.Preset == "hosts" || len(p.tcp) > 15 {
		return c, errors.New("助手限 16 台主机及常用 TCP 端口")
	}
	var ips, ps []string
	for _, t := range p.targets {
		ips = append(ips, t.ip)
	}
	for _, n := range p.tcp {
		if !commonAI(n) {
			return c, errors.New("助手仅可使用常用运维端口")
		}
		ps = append(ps, strconv.Itoa(n))
	}
	return BatchConfig{Targets: strings.Join(ips, ","), Ports: strings.Join(ps, ","), Preset: "no_ping", Speed: 1, Concurrency: 4, TimeoutMS: 800, IntervalMS: 50}, nil
}

func commonAI(n int) bool {
	for _, v := range cameraPorts {
		if n == v {
			return true
		}
	}
	return n == 53 || n == 123 || n == 445
}
func CommonAIPorts(raw string) bool {
	ports, e := portSet(raw)
	if e != nil || len(ports) == 0 || len(ports) > 15 {
		return false
	}
	for n := range ports {
		if !commonAI(n) {
			return false
		}
	}
	return true
}

func (p plan) scope() string {
	h := sha256.New()
	for _, t := range p.targets {
		fmt.Fprintln(h, t.ip)
	}
	fmt.Fprintln(h, p.tcp, p.udp, p.cfg.Preset, p.cfg.NoPing)
	return hex.EncodeToString(h.Sum(nil))
}

func ValidateInspection(c BatchConfig) error {
	p, e := resolvePlan(context.Background(), c)
	if e == nil && len(p.tcp) > 100 {
		return errors.New("轻量巡检最多 100 个 TCP 端口")
	}
	return e
}
