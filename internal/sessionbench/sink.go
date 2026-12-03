// SPDX-License-Identifier: GPL-3.0-only
package sessionbench

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"
)

type SinkConfig struct {
	Listen   string `json:"listen"`
	BasePort int    `json:"basePort"`
	Ports    int    `json:"ports"`
	Token    string `json:"token"`
	MaxConns int    `json:"maxConns"`
}

type SinkStatus struct {
	StartedAt int64  `json:"startedAt,omitempty"`
	Running   bool   `json:"running"`
	Listen    string `json:"listen"`
	BasePort  int    `json:"basePort"`
	Ports     int    `json:"ports"`
	Active    int    `json:"active"`
	MaxConns  int    `json:"maxConns"`
}

type sink struct {
	listeners []net.Listener
	status    SinkStatus
	mu        sync.Mutex
	conns     map[net.Conn]struct{}
	stopping  bool
	wg        sync.WaitGroup
}

type Manager struct {
	lifecycle sync.Mutex
	sink      *sink
	probeMu   sync.Mutex
	status    ProbeStatus
	cancel    context.CancelFunc
	done      chan struct{}
	nextDial  time.Time
}

func (m *Manager) StartSink(c SinkConfig) (SinkStatus, error) {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.sink != nil {
		return SinkStatus{}, errors.New("接收端已在运行")
	}
	if err := validConfig(c.BasePort, c.Ports, c.Token); err != nil {
		return SinkStatus{}, err
	}
	if _, err := ipv4(c.Listen, true); err != nil {
		return SinkStatus{}, err
	}
	if c.MaxConns < 0 || c.MaxConns > 20000 {
		return SinkStatus{}, errors.New("接收端握手数范围为 1 至 20000")
	}
	if c.MaxConns == 0 {
		c.MaxConns = 16
	}
	s := &sink{conns: make(map[net.Conn]struct{}), status: SinkStatus{StartedAt: time.Now().UnixMilli(), Running: true, Listen: c.Listen, BasePort: c.BasePort, Ports: c.Ports, MaxConns: min(32, c.MaxConns)}}
	for i := 0; i < c.Ports; i++ {
		port := c.BasePort + i
		ln, err := net.Listen("tcp4", net.JoinHostPort(c.Listen, strconv.Itoa(port)))
		if err != nil {
			s.close()
			return SinkStatus{}, fmt.Errorf("无法监听 %s:%d：%w", c.Listen, port, err)
		}
		s.listeners = append(s.listeners, ln)
	}
	m.sink = s
	for _, ln := range s.listeners {
		s.wg.Add(1)
		go s.accept(ln, c.Token)
	}
	return s.status, nil
}
func (s *sink) accept(ln net.Listener, token string) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			time.Sleep(25 * time.Millisecond)
			continue
		}
		s.mu.Lock()
		if s.stopping || len(s.conns) >= s.status.MaxConns {
			s.mu.Unlock()
			conn.Close()
			continue
		}
		s.conns[conn] = struct{}{}
		s.wg.Add(1)
		s.mu.Unlock()
		go s.serve(conn, token)
	}
}
func (s *sink) serve(c net.Conn, token string) {
	defer s.wg.Done()
	c.SetDeadline(time.Now().Add(time.Second))
	_ = handshakeSink(c, token)
	c.Close()
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
}
func (s *sink) close() {
	s.mu.Lock()
	s.stopping = true
	for _, ln := range s.listeners {
		ln.Close()
	}
	for c := range s.conns {
		c.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}
func (m *Manager) stopSink() {
	if m.sink != nil {
		m.sink.close()
		m.sink = nil
	}
}
func (m *Manager) StopSink() { m.lifecycle.Lock(); defer m.lifecycle.Unlock(); m.stopSink() }
func (m *Manager) SinkStatus() SinkStatus {
	m.lifecycle.Lock()
	defer m.lifecycle.Unlock()
	if m.sink == nil {
		return SinkStatus{}
	}
	m.sink.mu.Lock()
	defer m.sink.mu.Unlock()
	st := m.sink.status
	st.Active = len(m.sink.conns)
	return st
}
