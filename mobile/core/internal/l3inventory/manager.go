// SPDX-License-Identifier: GPL-3.0-only
// Package l3inventory collects read-only evidence within an operator-selected site.
package l3inventory

import (
	"context"
	"errors"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"sort"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/snmpaudit"
)

type Config struct {
	LinkRows     []Device `json:"-"`
	GatewayFirst bool     `json:"gatewayFirst"`
	Scope        string   `json:"scope"`
	Switch       string   `json:"switch"`
	Community    string   `json:"community"`
	Ports        bool     `json:"ports"`
	Confirmed    bool     `json:"confirmed"`
	Source       string   `json:"source"`
}
type Device struct {
	Model      string       `json:"model"`
	Serial     string       `json:"serial"`
	LinkIPv6   string       `json:"linkIPv6,omitempty"`
	TLS        *TLSIdentity `json:"tls,omitempty"`
	SMB        *SMBIdentity `json:"smb,omitempty"`
	Badges     []string     `json:"badges,omitempty"`
	VLAN       string       `json:"vlan,omitempty"`
	Activation string       `json:"activation,omitempty"`
	Services   []string     `json:"services,omitempty"`
	IP         string       `json:"ip"`
	MAC        string       `json:"mac"`
	Vendor     string       `json:"vendor"`
	Name       string       `json:"name"`
	Kind       string       `json:"kind"`
	Segment    string       `json:"segment"`
	Interface  string       `json:"interface"`
	Port       string       `json:"port"`
	RTT        int64        `json:"rtt"`
	Open       []int        `json:"open"`
	Evidence   []string     `json:"evidence"`
	URLs       []string     `json:"urls"`
}
type Status struct {
	Skipped []string `json:"skipped"`
	Running bool     `json:"running"`
	Started string   `json:"started"`
	Done    int      `json:"done"`
	Total   int      `json:"total"`
	Devices []Device `json:"devices"`
	Routes  []string `json:"routes"`
	Error   string   `json:"error"`
	Report  string   `json:"report"`
}
type Manager struct {
	mu       sync.Mutex
	state    Status
	cancel   context.CancelFunc
	finished chan struct{}
	closed   bool
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.state
	s.Devices = append([]Device{}, s.Devices...)
	s.Routes = append([]string{}, s.Routes...)
	return s
}
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
}
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	if m.cancel != nil {
		m.cancel()
	}
	done := m.finished
	m.mu.Unlock()
	if done != nil {
		<-done
	}
}
func privateIP(s string) bool {
	a, e := netip.ParseAddr(s)
	return e == nil && a.Is4() && (a.IsPrivate() || a.IsLinkLocalUnicast())
}
func scope(input string) (map[netip.Addr]string, error) {
	ips := map[netip.Addr]string{}
	for _, s := range strings.FieldsFunc(networkinput.Normalize(input), func(r rune) bool { return strings.ContainsRune(",，; \r\n\t", r) }) {
		p, e := netip.ParsePrefix(s)
		if e != nil {
			a, e := netip.ParseAddr(s)
			if e != nil {
				return nil, errors.New("请输入 IPv4 地址或 CIDR 网段")
			}
			p = netip.PrefixFrom(a, 32)
		}
		if !p.IsValid() || p.Bits() < 22 || !privateIP(p.Addr().String()) {
			return nil, errors.New("每段须为 /22 至 /32 的现场私有 IPv4 网段")
		}
		p = p.Masked()
		for ip := p.Addr(); p.Contains(ip); ip = ip.Next() {
			if p.Bits() < 31 && (ip == p.Addr() || !p.Contains(ip.Next())) {
				continue
			}
			ips[ip] = p.String()
			if len(ips) > 1024 {
				return nil, errors.New("每次最多盘点 1024 个地址")
			}
		}
	}
	return ips, nil
}

type Save func(context.Context, Status) (string, error)

func (m *Manager) Start(parent context.Context, c Config, workers int, save Save) error {
	if !c.Confirmed {
		return errors.New("请确认所选范围属于本次授权盘点的现场")
	}
	ips, err := scope(c.Scope)
	if err != nil {
		return err
	}
	if len(ips) == 0 && c.Switch == "" {
		return errors.New("请选择网段或输入核心交换机地址")
	}
	if c.Switch != "" && (!privateIP(c.Switch) || c.Community == "") {
		return errors.New("请输入核心交换机的私有 IPv4 地址和只读团体名")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.cancel != nil {
		return errors.New("已有盘点正在运行或工作台正在关闭")
	}
	ctx, cancel := context.WithTimeout(parent, 10*time.Minute)
	m.cancel = cancel
	m.finished = make(chan struct{})
	m.state = Status{Running: true, Started: time.Now().UTC().Format(time.RFC3339Nano), Total: len(ips)}
	go func() {
		err := m.run(ctx, c, ips, workers)
		var report string
		if err == nil && save != nil {
			report, err = save(ctx, m.Status())
		}
		cancel()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.state.Report = report
		m.state.Running = false
		m.cancel = nil
		if err != nil {
			m.state.Error = err.Error()
			if errors.Is(err, context.Canceled) {
				m.state.Error = "盘点已停止，已采集证据保留在本页"
			}
		}
		close(m.finished)
	}()
	return nil
}
func (m *Manager) run(ctx context.Context, c Config, ips map[netip.Addr]string, workers int) error {
	if c.Switch != "" {
		data, e := snmpaudit.ReadInventory(ctx, c.Switch, c.Community, c.Ports)
		if e != nil {
			return e
		}
		m.mu.Lock()
		m.state.Routes = data.Routes
		for _, r := range data.Neighbors {
			segment := r.Network
			if p := ips[netip.MustParseAddr(r.IP)]; p != "" {
				segment = p
			}
			m.state.Devices = mergeDevice(m.state.Devices, Device{IP: r.IP, MAC: r.MAC, Segment: segment, Vendor: lookupVendor(r.MAC), Interface: r.Interface, Port: r.Port, VLAN: r.VLAN, Evidence: []string{"L3-SNMP"}})
		}
		if data.PublicReadable {
			m.state.Devices = mergeDevice(m.state.Devices, Device{IP: c.Switch, Segment: ips[netip.MustParseAddr(c.Switch)], Evidence: []string{"L3-SNMP"}, Badges: []string{"SNMP public 可读"}})
		}
		m.mu.Unlock()
	}
	// Register known hardware before IP-only probes can claim an address.
	m.mu.Lock()
	knownSegments := make(map[netip.Addr]string, len(m.state.Devices))
	for _, row := range m.state.Devices {
		knownSegments[netip.MustParseAddr(row.IP)] = row.Segment
	}
	for _, row := range c.LinkRows {
		ip, err := netip.ParseAddr(row.IP)
		if err != nil || (!privateIP(ip.String()) && !(ip.Is6() && ip.IsLinkLocalUnicast() && row.LinkIPv6 == ip.String())) {
			continue
		}
		segment, inScope := ips[ip]
		if !inScope {
			segment, inScope = knownSegments[ip]
		}
		if !inScope && ip.Is6() {
			segment, inScope = "IPv6 链路本地", true
		}
		if !inScope {
			continue
		}
		row.IP, row.Segment = ip.String(), segment
		m.state.Devices = mergeDevice(m.state.Devices, row)
	}
	m.mu.Unlock()
	if c.GatewayFirst {
		skipped := reachableScopes(ctx, ips, func(ctx context.Context, ip netip.Addr) bool { return gatewayReply(ctx, ip, c.Source) })
		m.mu.Lock()
		m.state.Skipped = skipped
		m.state.Total = len(ips)
		m.mu.Unlock()
	}
	jobs := make(chan netip.Addr)
	var wg sync.WaitGroup
	for i := 0; i < min(max(1, workers/len(checkPorts)), len(ips)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ip := range jobs {
				d := observe(ctx, ip, c.Source)
				m.mu.Lock()
				m.state.Done++
				if len(d.Evidence) > 0 {
					d.Segment = ips[ip]
					m.state.Devices = mergeDevice(m.state.Devices, d)
				}
				m.mu.Unlock()
			}
		}()
	}
send:
	for ip := range ips {
		select {
		case <-ctx.Done():
			break send
		case jobs <- ip:
		}
	}
	close(jobs)
	wg.Wait()
	m.mu.Lock()
	sort.SliceStable(m.state.Devices, func(i, j int) bool {
		return netip.MustParseAddr(m.state.Devices[i].IP).Less(netip.MustParseAddr(m.state.Devices[j].IP))
	})
	m.mu.Unlock()
	return ctx.Err()
}
