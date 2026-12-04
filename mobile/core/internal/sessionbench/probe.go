// SPDX-License-Identifier: GPL-3.0-only
package sessionbench

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"strconv"
	"strings"
	"sync"
	"time"
)

const samplePeriod = 500 * time.Millisecond

type ProbeConfig struct {
	Target   string `json:"target"`
	LocalIP  string `json:"localIP"`
	BasePort int    `json:"basePort"`
	Ports    int    `json:"ports"`
	Token    string `json:"token"`
	// Optional adapter-specific read of the selected gateway. The callback must honor its deadline.
	CheckGateway func(context.Context) (time.Duration, error) `json:"-"`
}

type ProbeStatus struct {
	StartedAt      int64   `json:"startedAt,omitempty"`
	Target         string  `json:"target,omitempty"`
	Running        bool    `json:"running"`
	Phase          string  `json:"phase"`
	Samples        int     `json:"samples"`
	Total          int     `json:"total"`
	Failures       int     `json:"failures"`
	Active         int     `json:"active"`
	RTTMillis      float64 `json:"rttMillis"`
	BaselineMillis float64 `json:"baselineMillis"`
	GatewayState   string  `json:"gatewayState"`
	GatewayMillis  float64 `json:"gatewayMillis"`
	Reason         string  `json:"reason"`
}

func (m *Manager) StartProbe(cfg ProbeConfig) (ProbeStatus, error) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.done != nil {
		select {
		case <-m.done:
			m.stopProbe()
		default:
			return ProbeStatus{}, errors.New("配对诊断正在运行")
		}
	}
	if err := validConfig(cfg.BasePort, cfg.Ports, cfg.Token); err != nil {
		return ProbeStatus{}, err
	}
	cfg.Target = strings.TrimSpace(networkinput.Normalize(cfg.Target))
	if cfg.Target == "" || len(cfg.Target) > 253 || strings.ContainsAny(cfg.Target, "/:@?#[]\\ \t\r\n") {
		return ProbeStatus{}, errors.New("请输入一个接收端 IPv4 地址或主机名，端口请单独填写")
	}
	if cfg.LocalIP != "" {
		if _, err := ipv4(cfg.LocalIP, false); err != nil {
			return ProbeStatus{}, err
		}
	}
	if a, err := netip.ParseAddr(cfg.Target); err == nil {
		if _, err = ipv4(a.String(), false); err != nil {
			return ProbeStatus{}, err
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	st := ProbeStatus{StartedAt: time.Now().UnixMilli(), Target: cfg.Target, Running: true, Phase: "preflight", GatewayState: "unknown", Total: max(4, 2*cfg.Ports)}
	m.cancel = cancel
	m.done = make(chan struct{})
	m.update(func(s *ProbeStatus) { *s = st })
	go m.run(ctx, cfg, st.Total, m.done)
	return st, nil
}

func (m *Manager) update(f func(*ProbeStatus)) {
	m.probeMu.Lock()
	defer m.probeMu.Unlock()
	f(&m.status)
}
func (m *Manager) ProbeStatus() ProbeStatus {
	m.probeMu.Lock()
	defer m.probeMu.Unlock()
	if m.status.Phase == "" {
		return ProbeStatus{Phase: "idle", GatewayState: "unknown"}
	}
	return m.status
}
func (m *Manager) stopProbe() {
	if m.cancel != nil {
		m.cancel()
		<-m.done
		m.cancel = nil
		m.done = nil
	}
}
func (m *Manager) StopProbe() { m.lifecycle.Lock(); defer m.lifecycle.Unlock(); m.stopProbe() }
func (m *Manager) Close() {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	// Unblock the outgoing socket before closing incoming listeners.
	if m.cancel != nil {
		m.cancel()
	}
	m.stopSink()
	m.stopProbe()
}

func resolveTarget(ctx context.Context, target string) (netip.Addr, error) {
	if a, err := netip.ParseAddr(target); err == nil {
		return ipv4(a.String(), false)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", target)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("无法解析接收端主机名：%w", err)
	}
	for _, addr := range ips {
		if a, err := ipv4(addr.Unmap().String(), false); err == nil {
			return a, nil
		}
	}
	return netip.Addr{}, errors.New("接收端主机名没有可用的 IPv4 地址")
}

// nextDial is shared across sequential runs, so restarting a run cannot cause a burst.
func (m *Manager) pace(ctx context.Context) error {
	delay := time.Until(m.nextDial)
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	m.nextDial = time.Now().Add(samplePeriod)
	return nil
}

func (m *Manager) sample(ctx context.Context, d *net.Dialer, endpoint, token string) (time.Duration, error) {
	start := time.Now()
	deadline := start.Add(samplePeriod)
	dialCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	c, err := d.DialContext(dialCtx, "tcp4", endpoint)
	if err != nil {
		return time.Since(start), err
	}
	closeOnCancel := context.AfterFunc(ctx, func() { c.Close() })
	defer closeOnCancel()
	m.update(func(s *ProbeStatus) { s.Active = 1 })
	defer func() { c.Close(); m.update(func(s *ProbeStatus) { s.Active = 0 }) }()
	if err = c.SetDeadline(deadline); err == nil {
		err = handshakeClient(c, token)
	}
	return time.Since(start), err
}

func (m *Manager) gateway(ctx context.Context, check func(context.Context) (time.Duration, error), cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(samplePeriod)
	defer ticker.Stop()
	proven, missed := false, 0
	for {
		if ctx.Err() != nil {
			return
		}
		tick, stop := context.WithTimeout(ctx, samplePeriod)
		rtt, err := check(tick)
		if err == nil {
			err = tick.Err()
		}
		stop()
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			proven, missed = true, 0
			m.update(func(s *ProbeStatus) { s.GatewayState = "reachable"; s.GatewayMillis = millis(rtt) })
		} else if proven {
			missed++
			m.update(func(s *ProbeStatus) { s.GatewayState = "unreachable"; s.GatewayMillis = 0 })
			if missed >= 2 {
				cancel(errors.New("所选网关连续两次未响应"))
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func millis(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func (m *Manager) run(parent context.Context, cfg ProbeConfig, total int, done chan struct{}) {
	defer close(done)
	ctx, cancel := context.WithCancelCause(parent)
	var wg sync.WaitGroup
	var runErr error
	defer func() {
		cause := context.Cause(ctx)
		cancel(context.Canceled)
		wg.Wait()
		m.update(func(s *ProbeStatus) {
			s.Running = false
			switch {
			case errors.Is(cause, context.Canceled):
				s.Phase = "stopped"
				s.Reason = "已停止诊断"
			case cause != nil:
				s.Phase = "tripped"
				s.Reason = cause.Error()
				s.Failures++
			case runErr != nil:
				s.Phase = "tripped"
				s.Reason = runErr.Error()
				s.Failures++
			default:
				s.Phase = "completed"
			}
		})
	}()
	// Resolve once and pin the address across every port.
	ip, err := resolveTarget(ctx, cfg.Target)
	if err != nil {
		runErr = err
		return
	}
	dialer := net.Dialer{}
	if cfg.LocalIP != "" {
		dialer.LocalAddr = &net.TCPAddr{IP: net.ParseIP(cfg.LocalIP)}
	}
	var base time.Duration
	for i := 0; i < total; i++ {
		if err = m.pace(ctx); err != nil {
			return
		}
		port := cfg.BasePort + i%cfg.Ports
		rtt, err := m.sample(ctx, &dialer, net.JoinHostPort(ip.String(), strconv.Itoa(port)), cfg.Token)
		m.update(func(s *ProbeStatus) { s.RTTMillis = millis(rtt) })
		if err != nil {
			runErr = fmt.Errorf("端口 %d 的配对探测失败：%w", port, err)
			return
		}
		if base == 0 {
			base = rtt
			m.update(func(s *ProbeStatus) { s.BaselineMillis = millis(base) })
			if cfg.CheckGateway != nil {
				wg.Add(1)
				go func() { defer wg.Done(); m.gateway(ctx, cfg.CheckGateway, cancel) }()
			}
		}
		if rtt > samplePeriod || rtt > 5*base {
			runErr = errors.New("配对延迟超过基线 5 倍或 500 ms")
			return
		}
		m.update(func(s *ProbeStatus) {
			s.Samples++
			if s.Samples >= cfg.Ports {
				s.Phase = "probing"
			}
		})
	}
}
