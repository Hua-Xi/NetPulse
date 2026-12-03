// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"database/sql"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/sessionbench"
	"strings"
	"sync"
	"time"
	"unicode"
)

// A page owns its listeners and sampler. A stale callback from a closed page
// cannot start sockets or stop a newer page's session.
type benchPage struct {
	mu      sync.Mutex
	token   string
	id      uint32
	closed  bool
	manager *sessionbench.Manager
}

// The application may stay alive in the system tray after a window close.
func (p *benchPage) stopSockets() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.manager != nil {
		p.manager.Close()
	}
}

func (p *benchPage) shutdown() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	if p.manager != nil {
		p.manager.Close()
		p.manager = nil
	}
}
func (a *App) OpenSessionBench() (uint32, error) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return 0, errors.New("工作台已关闭")
	}
	if p.manager == nil {
		p.manager = &sessionbench.Manager{}
	}
	p.id++
	return p.id, nil
}
func (a *App) CloseSessionBench(id uint32) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.id == id && p.manager != nil {
		p.manager.Close()
		p.manager = nil
	}
}
func (p *benchPage) own(id uint32) error {
	if p.closed || p.manager == nil || id != p.id {
		return errors.New("此会话页已关闭，请重新打开")
	}
	return nil
}

func benchLocalIP(index int, prefix string) (string, error) {
	p, e := netip.ParsePrefix(prefix)
	if e != nil || !p.Addr().Is4() || !p.Addr().IsGlobalUnicast() && !p.Addr().IsLinkLocalUnicast() {
		return "", errors.New("请选择已连接网卡的 IPv4 地址")
	}
	nic, e := net.InterfaceByIndex(index)
	if e != nil || nic.Flags&net.FlagUp == 0 {
		return "", errors.New("所选网卡已断开")
	}
	addrs, e := nic.Addrs()
	if e != nil {
		return "", e
	}
	for _, v := range addrs {
		if ip, err := netip.ParsePrefix(v.String()); err == nil && ip == p {
			return p.Addr().String(), nil
		}
	}
	return "", errors.New("所选网卡的地址已变更")
}

type BenchReading struct {
	Token string                   `json:"token,omitempty"`
	Sink  sessionbench.SinkStatus  `json:"sink"`
	Probe sessionbench.ProbeStatus `json:"probe"`
}

func (a *App) SessionBenchStatus(id uint32) (BenchReading, error) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.own(id); e != nil {
		return BenchReading{}, e
	}
	result := BenchReading{Sink: p.manager.SinkStatus(), Probe: p.manager.ProbeStatus()}
	if result.Sink.Running {
		result.Token = p.token
	}
	return result, nil
}
func (a *App) StartSessionSink(id uint32, index int, prefix string, base, ports int) (string, error) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.own(id); e != nil {
		return "", e
	}
	addr, e := benchLocalIP(index, prefix)
	if e != nil {
		return "", e
	}
	token, e := sessionbench.GenerateToken()
	if e != nil {
		return "", e
	}
	_, e = p.manager.StartSink(sessionbench.SinkConfig{Listen: addr, BasePort: base, Ports: ports, Token: token, MaxConns: 8})
	if e != nil {
		return "", e
	}
	p.token = token
	return token, nil
}
func (a *App) StopSessionSink(id uint32) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.own(id) == nil {
		p.manager.StopSink()
	}
}
func (a *App) StartSessionProbe(id uint32, index int, prefix, target string, base, ports int, token string) error {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if e := p.own(id); e != nil {
		return e
	}
	local, e := benchLocalIP(index, prefix)
	if e != nil {
		return e
	}
	_, e = p.manager.StartProbe(sessionbench.ProbeConfig{CheckGateway: a.sessionGatewayEcho(index, local), LocalIP: local, Target: strings.TrimSpace(target), BasePort: base, Ports: ports, Token: token})
	return e
}
func (a *App) StopSessionProbe(id uint32) {
	p := &a.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.own(id) == nil {
		p.manager.StopProbe()
	}
}

type BenchBaseline struct {
	Scene  string `json:"scene"`
	Limit  int    `json:"limit"`
	Source string `json:"source"`
	Saved  string `json:"saved"`
}

func benchScene(scene string) (string, error) {
	scene = strings.TrimSpace(scene)
	if scene == "" || len(scene) > 120 || strings.IndexFunc(scene, unicode.IsControl) >= 0 {
		return "", errors.New("请输入有效的场景名（最多 120 字节）")
	}
	return scene, nil
}

const benchBaselineKind = "sessionbench-baseline"

func (a *App) SessionBaselineScenes() ([]string, error) {
	return a.store.DocumentNames(a.ctx, benchBaselineKind)
}
func (a *App) SessionBaseline(scene string) (BenchBaseline, error) {
	scene, e := benchScene(scene)
	if e != nil {
		return BenchBaseline{}, e
	}
	var b BenchBaseline
	e = a.store.Document(a.ctx, benchBaselineKind, scene, &b)
	if errors.Is(e, sql.ErrNoRows) {
		return BenchBaseline{Scene: scene}, nil
	}
	return b, e
}
func (a *App) SaveSessionBaseline(scene, source string, limit int) (BenchBaseline, error) {
	scene, e := benchScene(scene)
	if e != nil {
		return BenchBaseline{}, e
	}
	if source != "idle" && source != "rated" {
		return BenchBaseline{}, errors.New("请选择基准来源")
	}
	if _, e = sessionbench.Estimate(sessionbench.CapacityInput{Baseline: limit, Value: 0, Mode: "used", Scope: scene, BaselineScope: scene}); e != nil {
		return BenchBaseline{}, e
	}
	b := BenchBaseline{Scene: scene, Source: source, Limit: limit, Saved: time.Now().Format(time.RFC3339)}
	return b, a.store.PutDocument(a.ctx, benchBaselineKind, scene, b)
}
func (a *App) SessionCapacity(scene string, mode string, count int) (sessionbench.CapacityResult, error) {
	b, e := a.SessionBaseline(scene)
	if e != nil {
		return sessionbench.CapacityResult{}, e
	}
	if b.Limit == 0 {
		return sessionbench.CapacityResult{}, errors.New("请先保存本场景的基准")
	}
	return sessionbench.Estimate(sessionbench.CapacityInput{Baseline: b.Limit, Value: count, Mode: mode, Scope: strings.TrimSpace(scene), BaselineScope: b.Scene})
}
func (a *App) SessionSimulation(limit, target, step int) (sessionbench.SimulationResult, error) {
	return sessionbench.Simulate(sessionbench.SimulationInput{Limit: limit, Target: target, Step: step})
}
