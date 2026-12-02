// SPDX-License-Identifier: GPL-3.0-only
package sessionbench

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Try OS-assigned loopback port ranges rather than assuming a fixed test port.
func localSink(t *testing.T, m *Manager, ports, limit int) SinkConfig {
	t.Helper()
	for i := 0; i < 20; i++ {
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		port := l.Addr().(*net.TCPAddr).Port
		l.Close()
		cfg := SinkConfig{Listen: "127.0.0.1", BasePort: port, Ports: ports, Token: "shared-local-test", MaxConns: limit}
		if _, err = m.StartSink(cfg); err == nil {
			t.Cleanup(m.Close)
			return cfg
		}
	}
	t.Fatal("no free local test range")
	return SinkConfig{}
}

func waitFor(t *testing.T, test func() bool) {
	t.Helper()
	until := time.Now().Add(6 * time.Second)
	for !test() {
		if time.Now().After(until) {
			t.Fatal("condition did not become true")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestMultiportAuthenticationAndCleanup(t *testing.T) {
	var m Manager
	cfg := localSink(t, &m, 3, 6)
	var wg sync.WaitGroup
	for i := 0; i < cfg.Ports; i++ {
		port := cfg.BasePort + i
		for _, valid := range []bool{true, false} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				c, err := net.DialTimeout("tcp4", net.JoinHostPort(cfg.Listen, strconv.Itoa(port)), time.Second)
				if err != nil {
					t.Error(err)
					return
				}
				defer c.Close()
				c.SetDeadline(time.Now().Add(time.Second))
				token := cfg.Token
				if !valid {
					token += "x"
				}
				err = handshakeClient(c, token)
				if valid && err != nil || !valid && !errors.Is(err, errAuth) {
					t.Errorf("valid=%v err=%v", valid, err)
				}
				if valid {
					var x [1]byte
					if _, err := c.Read(x[:]); !errors.Is(err, io.EOF) {
						t.Errorf("server retained completed socket: %v", err)
					}
				}
			}()
		}
	}
	wg.Wait()
	waitFor(t, func() bool { return m.SinkStatus().Active == 0 })
	m.StopSink()
	for i := 0; i < cfg.Ports; i++ {
		c, err := net.DialTimeout("tcp4", net.JoinHostPort(cfg.Listen, strconv.Itoa(cfg.BasePort+i)), 100*time.Millisecond)
		if err == nil {
			c.Close()
			t.Fatal("listener survived stop")
		}
	}
}

func TestReceiverLimitTripsAndStopClosesIdle(t *testing.T) {
	var m Manager
	cfg := localSink(t, &m, 2, 1)
	blocked, err := net.Dial("tcp4", net.JoinHostPort(cfg.Listen, strconv.Itoa(cfg.BasePort)))
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	waitFor(t, func() bool { return m.SinkStatus().Active == 1 })
	if _, err = m.StartProbe(ProbeConfig{Target: cfg.Listen, LocalIP: cfg.Listen, BasePort: cfg.BasePort, Ports: cfg.Ports, Token: cfg.Token}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !m.ProbeStatus().Running })
	st := m.ProbeStatus()
	if st.Phase != "tripped" || st.Active != 0 || st.Failures != 1 || st.Samples != 0 {
		t.Fatal(st)
	}
	start := time.Now()
	m.Close()
	if time.Since(start) >= time.Second {
		t.Fatal("slow cleanup")
	}
	blocked.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	var x [1]byte
	if _, err := blocked.Read(x[:]); err == nil {
		t.Fatal("idle socket survived shutdown")
	} else if n, ok := err.(net.Error); ok && n.Timeout() {
		t.Fatal("idle socket remained open")
	}
}

func TestIdleDeadlineAndPartialBindRollback(t *testing.T) {
	var m Manager
	cfg := localSink(t, &m, 2, 2)
	addr := func(port int) string { return net.JoinHostPort(cfg.Listen, strconv.Itoa(port)) }
	conn, err := net.Dial("tcp4", addr(cfg.BasePort))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	waitFor(t, func() bool { return m.SinkStatus().Active == 1 })
	waitFor(t, func() bool { return m.SinkStatus().Active == 0 })
	m.StopSink()
	occupied, err := net.Listen("tcp4", addr(cfg.BasePort+1))
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	if _, err = m.StartSink(cfg); err == nil {
		t.Fatal("partially bound range accepted")
	}
	first, err := net.Listen("tcp4", addr(cfg.BasePort))
	if err != nil {
		t.Fatal("orphaned listener", err)
	}
	first.Close()
}

func TestNoFurtherPortWithoutPeerProof(t *testing.T) {
	var m Manager
	cfg := localSink(t, &m, 2, 1)
	// Stop the real sink and put an unrelated plain TCP peer on its base port.
	m.StopSink()
	addr := func(port int) string { return net.JoinHostPort(cfg.Listen, strconv.Itoa(port)) }
	l, err := net.Listen("tcp4", addr(cfg.BasePort))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	later, err := net.Listen("tcp4", addr(cfg.BasePort+1))
	if err != nil {
		t.Fatal(err)
	}
	defer later.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := l.Accept()
		if err == nil {
			defer c.Close()
			var b [36]byte
			io.ReadFull(c, b[:])
			c.Write(make([]byte, 68))
		}
	}()
	cfg.Token = "different"
	_, err = m.StartProbe(ProbeConfig{Target: cfg.Listen, BasePort: cfg.BasePort, Ports: 2, Token: cfg.Token})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return !m.ProbeStatus().Running })
	<-done
	if s := m.ProbeStatus(); s.Phase != "tripped" || s.Samples != 0 {
		t.Fatal(s)
	}
	later.(*net.TCPListener).SetDeadline(time.Now().Add(10 * time.Millisecond))
	if c, err := later.Accept(); err == nil {
		c.Close()
		t.Fatal("client advanced before authentication")
	}
}

func TestEmergencyStopInterruptsRead(t *testing.T) {
	var m Manager
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	cfg := ProbeConfig{Target: "127.0.0.1", BasePort: l.Addr().(*net.TCPAddr).Port, Ports: 1, Token: "123456"}
	_, err = m.StartProbe(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var b [36]byte
	if _, err = io.ReadFull(c, b[:]); err != nil {
		t.Fatal(err)
	}
	begin := time.Now()
	m.StopProbe()
	if time.Since(begin) >= time.Second {
		t.Fatal("stop took more than a second")
	}
	if s := m.ProbeStatus(); s.Running || s.Active != 0 || s.Phase != "stopped" || s.Failures != 0 {
		t.Fatal(s)
	}
	if _, err := c.Read(b[:]); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
}

// A predictable per-handshake delay avoids comparing loopback scheduler jitter
// to a sub-millisecond baseline. Each test completes only four small handshakes.
func timedPeer(t *testing.T, delays []time.Duration) (ProbeConfig, <-chan time.Time) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	times := make(chan time.Time, len(delays))
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(times)
		for _, d := range delays {
			c, err := l.Accept()
			if err != nil {
				return
			}
			times <- time.Now()
			time.Sleep(d)
			c.SetDeadline(time.Now().Add(time.Second))
			_ = handshakeSink(c, "123456")
			c.Close()
		}
	}()
	t.Cleanup(func() { l.Close(); <-done })
	return ProbeConfig{Target: "127.0.0.1", BasePort: l.Addr().(*net.TCPAddr).Port, Ports: 1, Token: "123456"}, times
}
func TestSequentialPacingAndHealthyFinish(t *testing.T) {
	var m Manager
	cfg, times := timedPeer(t, []time.Duration{20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond})
	cfg.CheckGateway = func(context.Context) (time.Duration, error) { return 3 * time.Millisecond, nil }
	if _, err := m.StartProbe(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartProbe(cfg); err == nil {
		t.Fatal("overlapping diagnostic permitted")
	}
	waitFor(t, func() bool { return !m.ProbeStatus().Running })
	s := m.ProbeStatus()
	if s.Phase != "completed" || s.Failures != 0 || s.Samples != 4 || s.GatewayState != "reachable" || s.GatewayMillis != 3 || s.Active != 0 {
		t.Fatal(s)
	}
	var prev time.Time
	for at := range times {
		if !prev.IsZero() && at.Sub(prev) < samplePeriod-40*time.Millisecond {
			t.Fatal("probe burst")
		}
		prev = at
	}
	m.Close()
}
func TestLatencyAndGatewayTrips(t *testing.T) {
	t.Run("latency", func(t *testing.T) {
		cfg, _ := timedPeer(t, []time.Duration{10 * time.Millisecond, 250 * time.Millisecond})
		var m Manager
		if _, err := m.StartProbe(cfg); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return !m.ProbeStatus().Running })
		if s := m.ProbeStatus(); s.Phase != "tripped" || s.Samples != 1 || !strings.Contains(s.Reason, "延迟") {
			t.Fatal(s)
		}
	})
	t.Run("gateway", func(t *testing.T) {
		cfg, _ := timedPeer(t, []time.Duration{20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond})
		n := 0
		cfg.CheckGateway = func(context.Context) (time.Duration, error) {
			n++
			if n == 1 {
				return time.Millisecond, nil
			}
			return 0, errors.New("unreachable")
		}
		var m Manager
		if _, err := m.StartProbe(cfg); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return !m.ProbeStatus().Running })
		if s := m.ProbeStatus(); s.Phase != "tripped" || s.GatewayState != "unreachable" || !strings.Contains(s.Reason, "网关") {
			t.Fatal(s)
		}
	})
}
