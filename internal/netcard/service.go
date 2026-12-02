package netcard

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"sort"

	"strings"
	"sync"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
	"netpulse/internal/storage"
)

type Address struct {
	IP     string `json:"ip"`
	Prefix int    `json:"prefix"`
	Skip   bool   `json:"skip"`
}
type Metric struct {
	Family    string `json:"family"`
	Value     int    `json:"value"`
	Automatic bool   `json:"automatic"`
}
type Route struct {
	Index           int    `json:"index"`
	Destination     string `json:"destination"`
	NextHop         string `json:"nextHop"`
	Metric          int    `json:"metric"`
	InterfaceMetric int    `json:"interfaceMetric"`
	Protocol        string `json:"protocol"`
}

// DNSSetting preserves manual vs automatic DNS independently of address DHCP.
type DNSSetting struct {
	Family  string   `json:"family"`
	Manual  bool     `json:"manual"`
	Servers []string `json:"servers"`
}
type Adapter struct {
	IPv4Evidence  []IPv4Evidence `json:"ipv4Evidence,omitempty"`
	BadNeighbors  []string       `json:"badNeighbors,omitempty"`
	DNSSettings   []DNSSetting   `json:"dnsSettings,omitempty"`
	Index         int            `json:"index"`
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	MAC           string         `json:"mac"`
	Status        string         `json:"status"`
	SpeedMbps     float64        `json:"speedMbps"`
	Duplex        string         `json:"duplex"`
	Wired         bool           `json:"wired"`
	DHCP          bool           `json:"dhcp"`
	IPv4          bool           `json:"ipv4"`
	Addresses     []Address      `json:"addresses"`
	Metrics       []Metric       `json:"metrics"`
	Gateways      []Route        `json:"gateways"`
	DNS           []string       `json:"dns"`
	LiveAddresses []string       `json:"liveAddresses"`
}
type Inventory struct {
	Admin    bool      `json:"admin"`
	Adapters []Adapter `json:"adapters"`
	Routes   []Route   `json:"routes"`
}
type Profile struct {
	Name      string    `json:"name"`
	DHCP      bool      `json:"dhcp"`
	Addresses []Address `json:"addresses"`
	Gateway   string    `json:"gateway"`
}
type Change struct {
	RemoteGuard bool    `json:"remoteGuard,omitempty"`
	Index       int     `json:"index"`
	ID          string  `json:"id"`
	Mode        string  `json:"mode"`
	Profile     Profile `json:"profile"`
	Metric      Metric  `json:"metric"`
	Target      string  `json:"target"`
	Prefix      int     `json:"prefix"`
	Backup      string  `json:"backup"`
	restore     Adapter
}
type Backup struct {
	GuardSeconds int     `json:"guardSeconds,omitempty"`
	MetricFamily string  `json:"metricFamily,omitempty"`
	ID           string  `json:"id"`
	Adapter      Adapter `json:"adapter"`
	Time         string  `json:"time"`
	Mode         string  `json:"mode"`
}
type Executor interface {
	Inspect(context.Context) (Inventory, error)
	Apply(context.Context, Adapter, Change) error
}
type Service struct {
	guard    rollbackGuard
	closed   bool
	Exec     Executor
	Store    *storage.Store
	mu       sync.Mutex
	arp      func(context.Context) (map[string]string, error)
	neighbor func(int, string) bool
	probe    func(context.Context, ping.Config, int) ping.Sample
}

func (s *Service) Inspect(ctx context.Context) (Inventory, error) { return s.Exec.Inspect(ctx) }
func (s *Service) SaveProfile(ctx context.Context, p Profile) error {
	if err := validateProfile(p); err != nil {
		return err
	}
	return s.Store.PutDocument(ctx, "profile", p.Name, p)
}
func (s *Service) Profiles(ctx context.Context) ([]Profile, error) {
	names, err := s.Store.DocumentNames(ctx, "profile")
	if err != nil {
		return nil, err
	}
	out := []Profile{}
	for _, n := range names {
		var p Profile
		if err = s.Store.Document(ctx, "profile", n, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}
func (s *Service) Backups(ctx context.Context) ([]Backup, error) {
	names, err := s.Store.DocumentNames(ctx, "netcard-backup")
	if err != nil {
		return nil, err
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	out := []Backup{}
	for _, n := range names {
		var b Backup
		if err = s.Store.Document(ctx, "netcard-backup", n, &b); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func validateProfile(p Profile) error {
	if p.DHCP {
		if len(p.Addresses) > 0 || p.Gateway != "" {
			return errors.New("DHCP 方案不能同时填写静态地址或网关")
		}
		return nil
	}
	if err := validateAddresses(p.Addresses); err != nil {
		return err
	}
	if p.Gateway != "" {
		gw, e := netip.ParseAddr(p.Gateway)
		if e != nil || !validIPv4(gw) {
			return errors.New("默认网关须为有效 IPv4")
		}
		inside := false
		for _, a := range p.Addresses {
			ip, _ := netip.ParseAddr(a.IP)
			if ip == gw {
				return errors.New("网关不能与本机地址相同")
			}
			if netip.PrefixFrom(ip, a.Prefix).Contains(gw) {
				inside = true
			}
		}
		if !inside {
			return errors.New("默认网关须属于方案中某个 IPv4 网段")
		}
	}
	return nil
}
func validIPv4(ip netip.Addr) bool {
	return ip.Is4() && !ip.IsMulticast() && !ip.IsLoopback() && !ip.IsUnspecified() && ip.String() != "255.255.255.255"
}
func validateAddresses(addresses []Address) error {
	if len(addresses) < 1 || len(addresses) > 16 {
		return errors.New("静态方案须有 1–16 个 IPv4 地址")
	}
	seen := map[netip.Addr]bool{}
	for _, a := range addresses {
		ip, e := netip.ParseAddr(a.IP)
		if e != nil || !validIPv4(ip) || a.Prefix < 1 || a.Prefix > 32 || seen[ip] {
			return errors.New("IPv4、前缀或重复地址无效")
		}
		if a.Prefix < 31 {
			p := netip.PrefixFrom(ip, a.Prefix).Masked()
			if ip == p.Addr() || ip == lastIP(p) {
				return errors.New("不能配置网络地址或广播地址")
			}
		}
		seen[ip] = true
	}
	return nil
}
func lastIP(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	for j := p.Bits(); j < 32; j++ {
		b[j/8] |= 1 << uint(7-j%8)
	}
	return netip.AddrFrom4(b)
}

func (s *Service) Change(ctx context.Context, c Change, confirmed bool) (Backup, error) {
	return s.change(ctx, c, confirmed, false)
}
func (s *Service) change(ctx context.Context, c Change, confirmed bool, heal bool) (Backup, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeLocked(ctx, c, confirmed, heal, nil)
}
func (s *Service) changeLocked(ctx context.Context, c Change, confirmed, heal bool, selected *Address) (Backup, error) {
	if !confirmed {
		return Backup{}, errors.New("请二次确认网卡变更")
	}
	if s.closed {
		return Backup{}, errors.New("网卡管理服务已关闭")
	}
	if s.guard.status.State == "pending" {
		return Backup{}, errors.New("请先确认网络正常，或等待倒计时结束自动还原")
	}
	if c.Mode == "office" {
		c.RemoteGuard = true
	}
	if !heal && c.RemoteGuard && c.Mode != "profile" && c.Mode != "office" {
		return Backup{}, errors.New("远程防失联模式用于修改 IP 方案")
	}
	state, err := s.Exec.Inspect(ctx)
	if err != nil {
		return Backup{}, err
	}
	if !state.Admin {
		return Backup{}, errors.New("请以管理员身份重新启动 NetPulse")
	}
	if s.Store == nil {
		return Backup{}, errors.New("SQLite 不可用，无法安全备份网卡")
	}
	var a Adapter
	for _, candidate := range state.Adapters {
		if candidate.Index == c.Index && candidate.ID == c.ID {
			a = candidate
			break
		}
	}
	if a.ID == "" {
		return Backup{}, errors.New("网卡标识已变化，请刷新后重新选择")
	}
	mode := c.Mode
	switch c.Mode {
	case "renewDHCP", "repairDNS":
		if c.Mode == "repairDNS" {
			valid := false
			for _, d := range a.DNSSettings {
				if d.Family == "IPv4" && (!d.Manual || len(d.Servers) > 0) {
					valid = true
				}
			}
			if !valid {
				return Backup{}, errors.New("无法备份 IPv4 DNS 设置，已取消变更")
			}
		}
		if !heal || !a.IPv4 || (c.Mode == "renewDHCP" && !a.DHCP) {
			return Backup{}, errors.New("网卡状态已变化，请重新检查")
		}
	case "profile":
		if !a.IPv4 {
			return Backup{}, errors.New("网卡没有启用 IPv4")
		}
		if err = validateProfile(c.Profile); err != nil {
			return Backup{}, err
		}
	case "alias":
		if !a.IPv4 || a.DHCP {
			return Backup{}, errors.New("辅助地址要求网卡已有静态 IPv4。添加辅助 IP 会禁用 DHCP，请先选择静态方案")
		}
		if err = validateAddresses(c.Profile.Addresses); err != nil {
			return Backup{}, err
		}
	case "temporary":
		if !a.IPv4 || a.DHCP || a.Status != "Up" {
			return Backup{}, errors.New("临时地址要求已经连接的静态 IPv4 网卡")
		}
		var ip Address
		ip, err = s.findCandidate(ctx, state, a, c.Target, c.Prefix)
		if err != nil {
			return Backup{}, err
		}
		c.Mode = "alias"
		c.Profile.Addresses = []Address{ip}
		if selected != nil {
			*selected = ip
		}
	case "metric":
		if c.Metric.Family != "IPv4" && c.Metric.Family != "IPv6" {
			return Backup{}, errors.New("跃点数须选 IPv4 或 IPv6")
		}
		if !c.Metric.Automatic && (c.Metric.Value < 1 || c.Metric.Value > 9999) {
			return Backup{}, errors.New("跃点数须为 1–9999")
		}
		exists := false
		for _, m := range a.Metrics {
			exists = exists || m.Family == c.Metric.Family
		}
		if !exists {
			return Backup{}, errors.New("该网卡未启用所选地址族")
		}
	case "office":
		var office Adapter
		if e := s.Store.Document(ctx, "office-network", a.ID, &office); e != nil {
			return Backup{}, errors.New("该网卡还没有办公网快照")
		}
		if office.ID != a.ID {
			return Backup{}, ErrAdapterChanged
		}
		c.restore = office
		c.Mode = "restoreIP"
	case "restore":
		var b Backup
		if err = s.Store.Document(ctx, "netcard-backup", c.Backup, &b); err != nil {
			return Backup{}, err
		}
		if b.Adapter.ID != a.ID {
			return Backup{}, errors.New("备份属于另一张网卡")
		}
		if b.Mode == "repairDNS" {
			c.Mode = "restoreDNS"
		} else if b.Mode == "metric" {
			c.Mode = "restoreMetrics"
			c.Profile = Profile{}
		} else {
			c.Mode = "restoreIP"
		}
		c.restore = b.Adapter
		if c.Mode == "restoreMetrics" && b.MetricFamily != "" {
			c.Metric.Family = b.MetricFamily
			c.restore.Metrics = metricFamily(c.restore.Metrics, b.MetricFamily)
		}
	default:
		return Backup{}, errors.New("未知变更类型")
	}
	if c.Mode == "profile" || c.Mode == "alias" {
		for _, x := range c.Profile.Addresses {
			for _, nic := range state.Adapters {
				for _, old := range nic.LiveAddresses {
					if x.IP == old && (nic.ID != a.ID || c.Mode == "alias") {
						return Backup{}, fmt.Errorf("%s 已配置在本机", x.IP)
					}
				}
			}
		}
	}
	nonce := make([]byte, 6)
	if _, err = rand.Read(nonce); err != nil {
		return Backup{}, err
	}
	now := time.Now().UTC()
	b := Backup{ID: now.Format("20060102T150405.000000000Z") + "-" + hex.EncodeToString(nonce), Adapter: a, Mode: mode, Time: now.Format(time.RFC3339Nano)}
	if heal {
		b.GuardSeconds = 30
	}
	if c.Mode == "restoreDNS" {
		b.Mode = "repairDNS"
	}
	if c.Mode == "restoreMetrics" {
		b.Mode = "metric"
	}
	if b.Mode == "metric" {
		b.MetricFamily = c.Metric.Family
	}
	if err = s.Store.PutDocument(ctx, "netcard-backup", b.ID, b); err != nil {
		return Backup{}, fmt.Errorf("备份失败，已取消修改：%w", err)
	}
	if err = s.Exec.Apply(ctx, a, c); err != nil {
		fallback := restoration(b)
		if c.Mode == "metric" || c.Mode == "restoreMetrics" {
			fallback.Mode = "restoreMetrics"
			if c.Metric.Family != "" {
				fallback.restore.Metrics = metricFamily(a.Metrics, c.Metric.Family)
			}
		}
		if c.Mode == "alias" {
			fallback.Mode = "removeAlias"
			fallback.Profile = c.Profile
		}
		repairCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		if errors.Is(err, ErrAdapterChanged) {
			return b, err
		}
		if repair := s.Exec.Apply(repairCtx, a, fallback); repair != nil {
			return b, fmt.Errorf("变更失败：%v；自动回滚失败：%v；请使用备份 %s", err, repair, b.ID)
		}
		return b, fmt.Errorf("变更失败，已恢复备份：%w", err)
	}
	if c.RemoteGuard {
		s.armGuard(b)
	}
	return b, nil
}
func metricFamily(metrics []Metric, family string) []Metric {
	result := []Metric{}
	for _, m := range metrics {
		if m.Family == family {
			result = append(result, m)
		}
	}
	return result
}

var ErrAdapterChanged = errors.New("网卡已更换或消失，停止修改")

func (s *Service) findCandidate(ctx context.Context, inv Inventory, a Adapter, raw string, bits int) (Address, error) {
	dst, e := netip.ParseAddr(strings.TrimSpace(raw))
	if e != nil || !validIPv4(dst) || bits < 24 || bits > 30 {
		return Address{}, errors.New("临时地址支持目标 IPv4 与 /24–/30 网段")
	}
	p := netip.PrefixFrom(dst, bits).Masked()
	used := map[string]bool{dst.String(): true}
	for _, nic := range inv.Adapters {
		for _, v := range nic.LiveAddresses {
			used[v] = true
		}
		for _, v := range nic.Gateways {
			used[v.NextHop] = true
		}
	}
	readARP := s.arp
	if readARP == nil {
		readARP = envcheck.ARP
	}
	occupied := s.neighbor
	if occupied == nil {
		occupied = neighborOccupied
	}
	probe := s.probe
	if probe == nil {
		probe = ping.Probe
	}
	arp, err := readARP(ctx)
	if err != nil {
		return Address{}, fmt.Errorf("无法读取 ARP 缓存：%w", err)
	}
	for ip := range arp {
		used[ip] = true
	}
	source := ""
	for _, v := range a.Addresses {
		if ip, er := netip.ParseAddr(v.IP); er == nil && p.Contains(ip) {
			source = ip.String()
			break
		}
	}
	count := 0
	for candidate := lastIP(p).Prev(); candidate != p.Addr() && count < 8; candidate = candidate.Prev() {
		ip := candidate.String()
		if used[ip] {
			continue
		}
		count++
		if ctx.Err() != nil {
			return Address{}, ctx.Err()
		}
		if occupied(a.Index, ip) {
			continue
		}
		r := probe(ctx, ping.Config{Target: ip, Source: source, TimeoutMS: 350}, 1)
		if r.Status != "timeout" && r.Status != "unreachable" {
			continue
		}
		fresh, err := readARP(ctx)
		if err != nil {
			return Address{}, err
		}
		if fresh[ip] != "" {
			continue
		}
		return Address{IP: ip, Prefix: bits, Skip: false}, nil
	}
	return Address{}, errors.New("没有找到可试用的临时地址，请手动填写经现场确认的地址")
}
