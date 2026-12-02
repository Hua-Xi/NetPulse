// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/sessionbench"
)

// A view owns both jobs. A late stop from the previous page cannot close the
// next page's listeners. The lease also reclaims sockets if a WebView crashes.
type benchPage struct {
	mu      sync.Mutex
	manager sessionbench.Manager
	view    string
	lease   *time.Timer
	until   time.Time
	closed  bool
}

func (p *benchPage) stopLocked() {
	if p.lease != nil {
		p.lease.Stop()
		p.lease = nil
	}
	p.manager.StopProbe()
	p.manager.StopSink()
	p.view = ""
}
func (p *benchPage) stop(permanent bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if permanent {
		p.closed = true
	}
	p.stopLocked()
}
func (p *benchPage) renewLocked() {
	p.until = time.Now().Add(12 * time.Second)
	if p.lease != nil {
		p.lease.Reset(time.Until(p.until))
		return
	}
	view := p.view
	p.lease = time.AfterFunc(time.Until(p.until), func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.view == view && !time.Now().Before(p.until) {
			p.stopLocked()
		}
	})
}

type benchCommand struct {
	View, Adapter, Source, Target, Token string
	BasePort, Ports                      int
}

func benchLocal(links network.Links, name, source string) (network.Interface, error) {
	ip := net.ParseIP(source)
	if ip != nil && ip.To4() != nil && (ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast()) && !ip.IsLoopback() {
		for _, a := range links.Interfaces {
			if name != "" && a.Name == name && a.IP == source && a.Transport != "vpn" && a.Transport != "cellular" {
				return a, nil
			}
		}
	}
	return network.Interface{}, errors.New("请选择当前连接的 Wi-Fi 或有线 IPv4 网卡")
}
func (s *Server) benchRequest(r *http.Request, action string) (any, error) {
	switch action {
	case "estimate":
		var input sessionbench.CapacityInput
		if err := parse(r, &input); err != nil {
			return nil, err
		}
		return sessionbench.Estimate(input)
	case "simulate":
		var input sessionbench.SimulationInput
		if err := parse(r, &input); err != nil {
			return nil, err
		}
		return sessionbench.Simulate(input)
	}
	var q benchCommand
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	p := &s.bench
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, errors.New("工作台已关闭")
	}
	if action == "open" {
		var key [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			return nil, err
		}
		p.stopLocked()
		p.view = hex.EncodeToString(key[:])
		p.renewLocked()
		return map[string]string{"view": p.view}, nil
	}
	if q.View == "" || q.View != p.view {
		return nil, errors.New("页面会话已结束，请重新打开本工具")
	}
	if action == "close" {
		p.stopLocked()
		return true, nil
	}
	p.renewLocked()
	switch action {
	case "stop":
		p.manager.StopProbe()
		p.manager.StopSink()
		return true, nil
	case "status":
		return map[string]any{"probe": p.manager.ProbeStatus(), "sink": p.manager.SinkStatus()}, nil
	case "sink", "probe":
		nic, err := benchLocal(s.net.Links(), q.Adapter, q.Source)
		if err != nil {
			return nil, err
		}
		if action == "probe" {
			return p.manager.StartProbe(sessionbench.ProbeConfig{CheckGateway: network.SessionGatewayEcho(q.Source, nic.Gateway), LocalIP: q.Source, Target: q.Target, Token: q.Token, BasePort: q.BasePort, Ports: q.Ports})
		}
		token, err := sessionbench.GenerateToken()
		if err != nil {
			return nil, err
		}
		state, err := p.manager.StartSink(sessionbench.SinkConfig{Listen: q.Source, Token: token, BasePort: q.BasePort, Ports: q.Ports})
		if err != nil {
			return nil, err
		}
		return map[string]any{"sink": state, "token": token}, nil
	}
	return nil, errors.New("未知会话诊断操作")
}
