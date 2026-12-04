// SPDX-License-Identifier: GPL-3.0-only
package routeload

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Request contains the parameters supplied by the local UI. Source is checked
// against the current interface inventory by the caller.
type Request struct {
	// nil uses the mode default; zero cancels only the user limit.
	LimitMbps *int   `json:"limitMbps,omitempty"`
	Method    string `json:"method"`
	Source    string `json:"source"`
	Target    string `json:"target"`
	PIN       string `json:"pin"`
	Scenario  string `json:"scenario"`
	Mode      string `json:"mode"`
	Guard     string `json:"guard"`
	Confirmed bool   `json:"confirmed"`
}

type Link struct {
	Prefix  netip.Prefix
	WiFi    bool
	Virtual bool
	Speed   float64
}

// PrivateIPv4 is shared by both platform entry points.
func PrivateIPv4(raw string) bool {
	ip, err := netip.ParseAddr(raw)
	return err == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func VirtualLink(name, rawIP string) bool {
	name = strings.ToLower(name)
	for _, indicator := range []string{"wintun", "tun", "clash", "sing-box", "tailscale", "vpn", "zerotier", "wireguard"} {
		if strings.Contains(name, indicator) {
			return true
		}
	}
	ip, err := netip.ParseAddr(rawIP)
	return name == "meta" || err == nil && netip.MustParsePrefix("198.18.0.0/15").Contains(ip)
}

type Measurement struct {
	SingleResult
	LimitMbps  *int       `json:"limitMbps,omitempty"`
	Method     string     `json:"method"`
	Scenario   string     `json:"scenario"`
	Mode       string     `json:"mode"`
	Warnings   []string   `json:"warnings,omitempty"`
	Stable     int        `json:"stable,omitempty"`
	AtLeast    bool       `json:"atLeast,omitempty"`
	Advice     string     `json:"advice,omitempty"`
	Rows       []Row      `json:"rows,omitempty"`
	Current    int        `json:"current,omitempty"`
	Confirming bool       `json:"confirming,omitempty"`
	Ended      *time.Time `json:"ended,omitempty"`
}

func pairedMeasurement(result Result) Measurement {
	out := Measurement{
		Method: "paired", LimitMbps: &result.LimitMbps, Scenario: result.Scenario, Mode: result.Mode, Warnings: result.Warnings,
		Stable: result.Stable, AtLeast: result.AtLeast, Advice: result.Advice, Rows: result.Rows,
		Current: result.Current, Confirming: result.Confirming,
	}
	out.Reason = result.Reason
	if !result.Ended.IsZero() {
		out.Ended = &result.Ended
	}
	return out
}

type ClientStatus struct {
	Running   bool         `json:"running"`
	StartedAt int64        `json:"startedAt,omitempty"`
	Error     string       `json:"error,omitempty"`
	Result    *Measurement `json:"result,omitempty"`
}

type ListenerStatus struct {
	Address   string   `json:"address"`
	Ports     []uint16 `json:"ports"`
	PIN       string   `json:"pin"`
	Busy      bool     `json:"busy"`
	StartedAt int64    `json:"startedAt"`
}

type Status struct {
	Client    ClientStatus    `json:"client"`
	Listener  *ListenerStatus `json:"listener,omitempty"`
	Addresses []string        `json:"addresses"`
	Baseline  *Measurement    `json:"baseline,omitempty"`
}

// Service retains one test and one optional receiver per application. Stopping
// a run cancels both its preparation and its traffic.
type Service struct {
	mu           sync.Mutex
	resolve      func(context.Context, string) ([]net.IPAddr, error)
	receiver     *Receiver
	manager      *Manager
	status       ClientStatus
	done         chan struct{}
	cancel       context.CancelFunc
	lastFinished time.Time
	baselinePath string
}

// SetResolver supplies Android's network resolver for subsequent single-device tests.
func (s *Service) SetResolver(fn func(context.Context, string) ([]net.IPAddr, error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolve = fn
}

func (s *Service) Receive(source string) error {
	if !PrivateIPv4(source) {
		return errors.New("请给接收端选择当前网卡的内网 IPv4")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return errors.New("请先停止本机正在进行的路由负载测试")
	}
	if s.receiver != nil && s.receiver.Status().Active {
		return errors.New("本机已有路由负载接收端")
	}
	receiver, err := StartReceiver(source)
	if err != nil {
		return err
	}
	s.receiver = receiver
	return nil
}

func (s *Service) StopReceiver() {
	s.mu.Lock()
	receiver := s.receiver
	s.receiver = nil
	s.mu.Unlock()
	if receiver != nil {
		_ = receiver.Close()
	}
}

func (s *Service) Start(q Request, link Link, mobile bool, guard, gateway Watch, baselinePath string) error {
	if q.Method != "paired" && q.Method != "single" {
		return errors.New("请选择双端测或单机测")
	}
	limit := 0
	if q.Method == "single" {
		limit = defaultSingleMbps
	}
	if q.LimitMbps != nil {
		limit = *q.LimitMbps
	}
	if err := validateLimit(limit); err != nil {
		return err
	}
	q.LimitMbps = &limit
	if strings.TrimSpace(q.Target) == "" || len(q.Target) > 2048 {
		return errors.New("请填写有效的测试目标")
	}
	if !PrivateIPv4(q.Source) {
		return errors.New("请选择当前连接现场网络的 IPv4 网卡")
	}
	if q.Scenario != "light" && q.Scenario != "office" && q.Scenario != "heavy" && q.Scenario != "upload" {
		return errors.New("请选择有效的测试场景")
	}
	if q.Mode != "low" && q.Mode != "extreme" {
		return errors.New("请选择有效的测试力度")
	}
	if q.Method == "single" && (q.Mode != "low" || !q.Confirmed) {
		return errors.New("单机测请使用低压模式，并确认你有权使用此测速源")
	}
	if q.Mode == "extreme" && !q.Confirmed {
		return errors.New("请先确认极限摸底的使用风险")
	}
	if q.Method == "paired" {
		target, err := netip.ParseAddrPort(strings.TrimSpace(q.Target))
		if err != nil || !PrivateIPv4(target.Addr().String()) || target.Port() < 37932 || target.Port() > 37963 {
			return errors.New("请输入另一台 NetPulse 接收端公布的内网 IPv4 和端口")
		}
		if target.Addr().String() == q.Source {
			return errors.New("双端测请使用另一台设备作为接收端")
		}
		if len(q.PIN) != 4 || strings.IndexFunc(q.PIN, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			return errors.New("请输入接收端的四位校验码")
		}
	}
	if q.Guard != "" && (guard == nil || !PrivateIPv4(q.Guard)) {
		return errors.New("盯防 IP 须为有效的内网 IPv4")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.done != nil {
		return errors.New("已有路由负载测试在运行")
	}
	if s.receiver != nil && s.receiver.Status().Active {
		return errors.New("双端测请使用另一台设备作为接收端，先关闭本机接收端")
	}
	var warnings []string
	if link.WiFi {
		warnings = append(warnings, "无线信号可能影响测试，测主路由时优先用网线")
	}
	if link.Speed > 0 && link.Speed <= 100 {
		warnings = append(warnings, "当前链路协商速率为百兆或以下")
	}
	if link.Virtual {
		warnings = append(warnings, "检测到 VPN 或代理虚拟网卡，请核对实际出网链路")
	}
	if target, err := netip.ParseAddrPort(strings.TrimSpace(q.Target)); q.Method == "paired" &&
		err == nil && link.Prefix.IsValid() && link.Prefix.Contains(target.Addr()) {
		warnings = append(warnings, "两台设备同网段，本轮可能只测到交换链路")
	}
	if !s.lastFinished.IsZero() && time.Since(s.lastFinished) < 15*time.Second {
		warnings = append(warnings, "距上轮不足 15 秒，旧连接可能仍占用路由器资源")
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.done, s.cancel = make(chan struct{}), cancel
	s.baselinePath = baselinePath
	s.status = ClientStatus{Running: true, StartedAt: time.Now().UnixMilli(), Result: &Measurement{
		Method: q.Method, LimitMbps: q.LimitMbps, Scenario: q.Scenario, Mode: q.Mode, Warnings: warnings,
	}}
	go s.run(ctx, q, mobile, guard, gateway, warnings, s.resolve)
	return nil
}

func (s *Service) run(ctx context.Context, q Request, mobile bool, guard, gateway Watch, warnings []string, resolve func(context.Context, string) ([]net.IPAddr, error)) {
	measurement := Measurement{Method: q.Method, LimitMbps: q.LimitMbps, Scenario: q.Scenario, Mode: q.Mode, Warnings: warnings}
	var err error
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.status.Running = false
		if measurement.Ended == nil {
			now := time.Now()
			measurement.Ended = &now
		}
		s.status.Result = &measurement
		if ctx.Err() != nil {
			measurement.Reason = "已手动停止"
		} else if err != nil {
			s.status.Error = err.Error()
		}
		s.manager = nil
		s.lastFinished = time.Now()
		s.cancel()
		close(s.done)
		s.done, s.cancel = nil, nil
	}()
	if q.Method == "single" {
		cfg := SingleConfig{URL: q.Target, Authorized: q.Confirmed, Source: q.Source, GatewayProbe: gateway, LimitMbps: *q.LimitMbps}
		if resolve != nil {
			cfg.Lookup = func(ctx context.Context, _ string, host string) ([]netip.Addr, error) {
				addresses, err := resolve(ctx, host)
				if err != nil {
					return nil, err
				}
				var ipv4 []netip.Addr
				for _, addr := range addresses {
					if ip, ok := netip.AddrFromSlice(addr.IP.To4()); ok {
						ipv4 = append(ipv4, ip)
					}
				}
				return ipv4, nil
			}
		}
		measurement.SingleResult, err = RunSingle(ctx, cfg)
		return
	}

	wire, e := OpenSession(ctx, strings.TrimSpace(q.Target), q.PIN, q.Source)
	if e != nil {
		err = e
		return
	}
	if *q.LimitMbps > 0 {
		// Confirm the peer supports paced downloads before starting load.
		check, cancel := context.WithTimeout(ctx, operationTimeout)
		err = wire.Burst(check, true, 1, bytesPerMbps)
		cancel()
		if err != nil {
			_ = wire.Close()
			err = errors.New("限速配对未通过，请确认接收端已升级并可正常连接")
			return
		}
	}
	manager := NewManager()
	defer manager.Close()
	err = manager.Start(ctx, Config{Scenario: q.Scenario, Mode: q.Mode, Mobile: mobile, LimitMbps: *q.LimitMbps, Confirmed: q.Confirmed, Warnings: warnings}, wire, guard)
	if err != nil {
		_ = wire.Close()
		return
	}
	s.mu.Lock()
	s.manager = manager
	s.mu.Unlock()
	timer := time.NewTicker(75 * time.Millisecond)
	defer timer.Stop()
	for {
		result := manager.Status()
		measurement = pairedMeasurement(result)
		if !result.Running {
			return
		}
		select {
		case <-ctx.Done():
			manager.Stop()
			measurement = pairedMeasurement(manager.Status())
			return
		case <-timer.C:
		}
	}
}

func (s *Service) Stop() {
	s.mu.Lock()
	done, cancel := s.done, s.cancel
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(450 * time.Millisecond):
	}
}

func (s *Service) Close() {
	s.Stop()
	s.StopReceiver()
}

func (s *Service) View(addresses []string, baselinePath string) Status {
	s.mu.Lock()
	status := Status{Client: s.status, Addresses: addresses}
	if status.Addresses == nil {
		status.Addresses = []string{}
	}
	if s.manager != nil && status.Client.Running {
		measurement := pairedMeasurement(s.manager.Status())
		status.Client.Result = &measurement
	}
	if s.receiver != nil {
		receiver := s.receiver.Status()
		if receiver.Active {
			status.Listener = &ListenerStatus{receiver.Address, receiver.Ports, receiver.Code, receiver.Busy, receiver.StartedAt}
		}
	}
	s.mu.Unlock()
	if baselinePath != "" {
		status.Baseline = loadBaseline(baselinePath)
	}
	return status
}

// SaveBaseline stores the latest measured result, without an address, a PIN or
// a source URL. Callers select the current site's path.
func (s *Service) SaveBaseline(path string) error {
	if path == "" {
		return errors.New("当前现场暂无可写入的本地目录")
	}
	s.mu.Lock()
	result := s.status.Result
	canSave := s.baselinePath == path && !s.status.Running && s.status.Error == "" && result != nil &&
		(result.Stable > 0 || result.DownloadedBytes > 0)
	s.mu.Unlock()
	if !canSave {
		return errors.New("测试完成并有实际读数后才可保存基准")
	}
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".routeload-baseline-*")
	if err != nil {
		return fmt.Errorf("无法创建本地基准文件: %w", err)
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func loadBaseline(path string) *Measurement {
	file, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	var result Measurement
	if err := json.NewDecoder(io.LimitReader(file, 64<<10)).Decode(&result); err != nil {
		return nil
	}
	return &result
}
