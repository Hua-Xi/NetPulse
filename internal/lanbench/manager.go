// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"time"
)

type ListenerStatus struct {
	Address   string `json:"address"`
	Port      int    `json:"port"`
	PIN       string `json:"pin"`
	StartedAt int64  `json:"startedAt"`
	Busy      bool   `json:"busy"`
}

type ClientStatus struct {
	Source    string   `json:"source,omitempty"`
	Running   bool     `json:"running"`
	Target    string   `json:"target"`
	StartedAt int64    `json:"startedAt"`
	Progress  Progress `json:"progress"`
	Result    *Result  `json:"result,omitempty"`
	Error     string   `json:"error,omitempty"`
}

type Status struct {
	Addresses []string        `json:"addresses"`
	Listener  *ListenerStatus `json:"listener,omitempty"`
	Client    ClientStatus    `json:"client"`
}

// Manager owns the sockets independently of any view.
type Manager struct {
	commands sync.Mutex
	mu       sync.Mutex
	listener *receiver
	client   ClientStatus
	cancel   context.CancelFunc
	done     chan struct{}
	closed   bool
}

func (m *Manager) Status() Status {
	return m.status(true)
}

func (m *Manager) Activity() Status {
	return m.status(false)
}

func (m *Manager) status(includeAddresses bool) Status {
	var available []string
	if includeAddresses {
		available = addresses()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	view := Status{Client: m.client, Addresses: available}
	if r := m.listener; r != nil && r.ctx.Err() == nil {
		r.mu.Lock()
		view.Listener = &ListenerStatus{Address: socketAddress(r.ip, r.port), Port: r.port, StartedAt: r.started.UnixMilli(), Busy: r.active != nil}
		if includeAddresses {
			view.Listener.PIN = r.code
		}
		r.mu.Unlock()
	}
	return view
}

func (m *Manager) StartReceiver(ip string, port int) error {
	m.commands.Lock()
	defer m.commands.Unlock()
	if m.closed {
		return errors.New("测速已关闭")
	}
	if port == 0 {
		port = DefaultPort
	}
	m.mu.Lock()
	old := m.listener
	m.mu.Unlock()
	if old != nil {
		if old.ctx.Err() == nil {
			return errors.New("测速接收端已开启")
		}
		old.close()
	}
	r, err := listen(ip, port)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.listener = r
	m.mu.Unlock()
	return nil
}

func (m *Manager) StopReceiver() {
	m.commands.Lock()
	defer m.commands.Unlock()
	m.stopReceiver()
}

func (m *Manager) stopReceiver() {
	m.mu.Lock()
	r := m.listener
	m.listener = nil
	m.mu.Unlock()
	if r != nil {
		r.close()
	}
}

func (m *Manager) Start(c Config) error { return m.StartGuarded(c, nil) }

func (m *Manager) StartGuarded(c Config, echo Echo) error {
	m.commands.Lock()
	defer m.commands.Unlock()
	if m.closed {
		return errors.New("测速已关闭")
	}
	target, err := endpoint(c.Target)
	if err != nil {
		return err
	}
	if !pinPattern.MatchString(c.PIN) {
		return errors.New("请输入对端显示的四位测速校验码")
	}
	if c.Source != "" {
		source, err := netip.ParseAddr(c.Source)
		if err != nil || !localAddress(source) {
			return errors.New("请选择本机局域网 IPv4")
		}
	}
	if err = validateGuards(c, echo); err != nil {
		return err
	}
	phases, err := c.phases()
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.client.Running {
		return errors.New("已有内网测速正在运行")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	m.client = ClientStatus{Source: c.Source, Running: true, Target: target.String(), StartedAt: time.Now().UnixMilli(), Progress: Progress{Phase: phases[0].Phase, Total: phases[0].Seconds}}
	go func() {
		defer cancel()
		defer close(done)
		measureCtx, stop := context.WithCancelCause(ctx)
		defer stop(nil)
		progress := func(p Progress) { m.mu.Lock(); m.client.Progress = p; m.mu.Unlock() }
		var result Result
		var err error
		if len(c.Guards) != 0 {
			progress(Progress{Phase: "baseline", Total: 2})
			var guards []guardTarget
			guards, err = guardBaseline(measureCtx, c, echo)
			if err == nil {
				finished := make(chan struct{})
				go func() { defer close(finished); watchGuards(measureCtx, c, echo, guards, stop) }()
				result, err = run(measureCtx, c, target, phases, progress)
				stop(nil)
				<-finished
			}
		} else {
			result, err = run(measureCtx, c, target, phases, progress)
		}
		var tripped guardFailure
		if errors.As(context.Cause(measureCtx), &tripped) {
			result.Protection = tripped.Error()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.client.Running = false
		if result.source != "" {
			m.client.Source = result.source
		}
		switch {
		case ctx.Err() != nil:
			m.client.Error = "已停止测速"
		case result.Protection != "":
			m.client.Result = &result
		case err != nil:
			m.client.Error = err.Error()
		default:
			m.client.Result = &result
		}
	}()
	return nil
}

func (m *Manager) Stop() {
	m.commands.Lock()
	defer m.commands.Unlock()
	m.stopClient()
}

func (m *Manager) stopClient() {
	if m.cancel != nil {
		m.cancel()
		<-m.done
		m.cancel, m.done = nil, nil
	}
}

func (m *Manager) Close() {
	m.commands.Lock()
	defer m.commands.Unlock()
	m.closed = true
	m.stopClient()
	m.stopReceiver()
}
