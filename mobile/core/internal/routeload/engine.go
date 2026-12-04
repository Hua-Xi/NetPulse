// SPDX-License-Identifier: GPL-3.0-only

package routeload

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"
)

type scenario struct {
	long, short, peakKbps, packets, uploadPercent int
}

// Source units are per simulated device. peakKbps applies during each burst.
var scenarios = map[string]scenario{
	"light":  {10, 2, 600, 2, 20},
	"office": {20, 4, 1800, 4, 20},
	"heavy":  {30, 8, 4000, 6, 20},
	"upload": {15, 4, 3000, 4, 80},
}

type Config struct {
	LimitMbps int `json:"limitMbps,omitempty"`
	Scenario  string
	Mode      string
	Mobile    bool
	Confirmed bool
	Warnings  []string
}

// Transport is an authenticated test session. Operations must respect
// cancellation, and an established hold belongs to the caller until closed.
type Transport interface {
	Hold(context.Context) (io.Closer, error)
	Probe(context.Context) (time.Duration, error)
	Echo(context.Context) (time.Duration, error)
	Burst(ctx context.Context, download bool, bytes, bytesPerSec int) error
	Close() error
}

type Watch func(context.Context) (time.Duration, error)

type Row struct {
	Devices int      `json:"devices"`
	RTTMs   *float64 `json:"rttMs,omitempty"`
	LossPct *float64 `json:"lossPct,omitempty"`
	Feel    string   `json:"feel"`
}

type Result struct {
	LimitMbps  int       `json:"limitMbps"`
	Running    bool      `json:"running"`
	Started    time.Time `json:"started"`
	Ended      time.Time `json:"ended"`
	Scenario   string    `json:"scenario"`
	Mode       string    `json:"mode"`
	Warnings   []string  `json:"warnings,omitempty"`
	Stable     int       `json:"stable"`
	AtLeast    bool      `json:"atLeast"`
	Reason     string    `json:"reason,omitempty"`
	Advice     string    `json:"advice,omitempty"`
	Rows       []Row     `json:"rows"`
	Current    int       `json:"current,omitempty"`
	Confirming bool      `json:"confirming,omitempty"`
}

type timing struct {
	stage, ramp, interval, confirm, sample, tick, timeout time.Duration
}

var standardTiming = timing{
	stage: 5 * time.Second, ramp: time.Second, interval: time.Second,
	confirm: 2 * time.Second, sample: 100 * time.Millisecond, tick: 25 * time.Millisecond,
	timeout: 400 * time.Millisecond,
}

type Manager struct {
	mu     sync.Mutex
	result Result
	cancel context.CancelFunc
	done   chan struct{}
	timing timing
}

func NewManager() *Manager {
	return &Manager{timing: standardTiming}
}

func stages(mobile, extreme bool) []int {
	defaults := []int{5, 10, 20, 35, 50}
	switch {
	case mobile && extreme:
		return append(defaults, 80, 100)
	case mobile:
		return defaults
	case extreme:
		return append(defaults, 80, 120, 200, 300)
	default:
		return append(defaults, 80)
	}
}

func (m *Manager) Start(parent context.Context, cfg Config, wire Transport, watch Watch) error {
	if err := validateLimit(cfg.LimitMbps); err != nil {
		return err
	}
	if cfg.Scenario == "" {
		cfg.Scenario = "office"
	}
	profile, ok := scenarios[cfg.Scenario]
	if !ok {
		return errors.New("请选择有效测试场景")
	}
	if cfg.Mode == "" {
		cfg.Mode = "low"
	}
	if cfg.Mode != "low" && cfg.Mode != "extreme" {
		return errors.New("请选择有效测试模式")
	}
	extreme := cfg.Mode == "extreme"
	if extreme && !cfg.Confirmed {
		return errors.New("请先确认当前是下班窗口或独立测试环境")
	}
	if wire == nil || parent.Err() != nil {
		return errors.New("请重新连接测试接收端")
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cancel != nil {
		return errors.New("已有路由负载测试正在运行")
	}
	ctx, cancel := context.WithCancel(parent)
	m.cancel = cancel
	m.done = make(chan struct{})
	m.result = Result{Running: true, Started: time.Now(), Scenario: cfg.Scenario, Mode: cfg.Mode, LimitMbps: cfg.LimitMbps,
		Warnings: slices.Clone(cfg.Warnings), Rows: []Row{}}
	clock := m.timing
	if clock == (timing{}) {
		clock = standardTiming
	}
	if extreme {
		clock.interval /= 2
	}
	go m.run(ctx, cfg, profile, wire, watch, clock)
	return nil
}

func (m *Manager) Status() Result {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := m.result
	result.Rows = slices.Clone(result.Rows)
	result.Warnings = slices.Clone(result.Warnings)
	return result
}

// Stop cancels work and waits until the run and its sockets are fully closed.
func (m *Manager) Stop() {
	m.mu.Lock()
	cancel, done := m.cancel, m.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (m *Manager) Close() { m.Stop() }

type run struct {
	wire      Transport
	watch     Watch
	baseline  time.Duration
	watchBase time.Duration
	holds     []io.Closer
}

func (m *Manager) run(ctx context.Context, cfg Config, profile scenario, wire Transport, watch Watch, clock timing) {
	test := run{wire: wire, watch: watch}
	defer func() {
		// Closing the session also closes sockets that are still in flight.
		_ = wire.Close()
		for _, hold := range test.holds {
			_ = hold.Close()
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.cancel()
		m.result.Running = false
		m.result.Current = 0
		m.result.Confirming = false
		m.result.Ended = time.Now()
		close(m.done)
		m.cancel, m.done = nil, nil
	}()
	baseline, err := measureBaseline(ctx, wire.Probe, clock)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			m.finish("测试已手动停止", "需要时可重新测一轮。", true)
		case localLimit(err):
			m.finish(localReason, localAdvice, true)
		case errors.Is(err, ErrPeerLimit):
			m.finish(receiverLimit.reason(), receiverLimit.advice(), true)
		default:
			m.finish("空载延迟未测到，未开始加压", "先确认接收端连接和网线，再重新测空载。", false)
		}
		return
	}
	test.baseline = baseline
	if watch != nil {
		if test.watchBase, err = measureBaseline(ctx, watch, clock); err != nil {
			if ctx.Err() != nil {
				m.finish("测试已手动停止", "需要时可重新测一轮。", true)
			} else {
				m.finish("盯防地址空载无稳定应答，未开始加压", "核对业务地址是否能应答后再测试。", false)
			}
			return
		}
	}
	extreme := cfg.Mode == "extreme"
	levels := stages(cfg.Mobile, extreme)
	limit := maxClientHolds()
	for i, level := range levels {
		if ctx.Err() != nil {
			break
		}
		if level*profile.long > limit {
			m.finish(localReason, localAdvice, true)
			return
		}
		m.current(level, false)
		row, outcome := test.stage(ctx, profile, level, cfg.LimitMbps, extreme, clock, func() { m.current(level, true) }, func() { m.current(level, false) })
		m.mu.Lock()
		m.result.Rows = append(m.result.Rows, row)
		if outcome == success {
			m.result.Stable = level
		}
		m.mu.Unlock()
		if outcome != success {
			m.finish(outcome.reason(), outcome.advice(), outcome.lowerBound())
			return
		}
		if i+1 == len(levels) {
			m.finish("余量充足，未测到上限", "本轮最高档通过，可在维护窗口再按现场需要复测。", true)
			return
		}
		if !sleep(ctx, clock.interval) {
			break
		}
	}
	m.finish("测试已手动停止", "需要时可重新测一轮。", true)
}

func (m *Manager) current(level int, confirming bool) {
	m.mu.Lock()
	m.result.Current = level
	m.result.Confirming = confirming
	m.mu.Unlock()
}

func (m *Manager) finish(reason, advice string, lowerBound bool) {
	m.mu.Lock()
	m.result.Reason, m.result.Advice = reason, advice
	m.result.AtLeast = lowerBound && m.result.Stable > 0
	m.mu.Unlock()
}

func measureBaseline(ctx context.Context, probe Watch, clock timing) (time.Duration, error) {
	var samples []time.Duration
	for i := 0; i < 5; i++ {
		op, cancel := context.WithTimeout(ctx, clock.timeout)
		rtt, err := probe(op)
		cancel()
		if err == nil && rtt > 0 {
			samples = append(samples, rtt)
		} else if localLimit(err) || errors.Is(err, ErrPeerLimit) {
			return 0, err
		}
		if i < 4 && !sleep(ctx, clock.sample) {
			return 0, ctx.Err()
		}
	}
	if len(samples) < 3 {
		return 0, errors.New("有效空载样本不足")
	}
	return p90(samples), nil
}

func sleep(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}
