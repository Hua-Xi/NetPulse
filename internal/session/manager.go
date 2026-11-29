// Package session owns task lifetimes. The desktop and CLI use the same
// orchestrators; cancelling or closing waits for all owned workers to exit.
package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"netpulse/internal/diag"
	"netpulse/internal/monitor"
	"netpulse/internal/mtr"
	"netpulse/internal/ping"
	"netpulse/internal/probeops"
	"netpulse/internal/storage"
)

const MaxSamples = 10000

type Session struct {
	Playback        []MTRFrame             `json:"playback,omitempty"`
	MOS             float64                `json:"mos,omitempty"`
	Grade           string                 `json:"grade,omitempty"`
	ID              string                 `json:"id"`
	Kind            string                 `json:"kind"`
	Target          string                 `json:"target"`
	State           string                 `json:"state"`
	StartedAt       string                 `json:"startedAt"`
	FinishedAt      string                 `json:"finishedAt"`
	Error           string                 `json:"error"`
	StorageWarning  string                 `json:"storageWarning"`
	Config          string                 `json:"config"`
	Samples         []ping.Sample          `json:"samples"`
	Stats           ping.Stats             `json:"stats"`
	Hops            []mtr.Hop              `json:"hops"`
	Round           int                    `json:"round"`
	RouteChanges    []mtr.RouteChange      `json:"routeChanges"`
	LoopDetected    bool                   `json:"loopDetected"`
	MTUResult       *probeops.MTUResult    `json:"mtuResult"`
	SizeResults     []probeops.SizeResult  `json:"sizeResults"`
	SweepResults    []probeops.SweepResult `json:"sweepResults"`
	RetainedSamples int                    `json:"retainedSamples"`
	Truncated       bool                   `json:"truncated"`
}
type MTRFrame struct {
	Round int       `json:"round"`
	Time  string    `json:"time"`
	Hops  []mtr.Hop `json:"hops"`
}
type task struct {
	data   Session
	cancel context.CancelFunc
	done   chan struct{}
}
type Manager struct {
	mu     sync.Mutex
	ctx    context.Context
	store  *storage.Store
	tasks  map[string]*task
	wg     sync.WaitGroup
	closed bool
}

func New(ctx context.Context, store *storage.Store) *Manager {
	return &Manager{ctx: ctx, store: store, tasks: map[string]*task{}}
}

type updateFn func(func(*Session))

func (m *Manager) start(kind, target string, config any, run func(context.Context, updateFn) error) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	id := hex.EncodeToString(buf)
	encoded, err := json.Marshal(config)
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return "", errors.New("软件正在关闭，无法启动新任务")
	}
	active := 0
	for _, t := range m.tasks {
		if t.data.State == "running" {
			active++
		}
	}
	if active >= 2 {
		m.mu.Unlock()
		return "", errors.New("同时最多运行 2 个任务，请先停止其他任务")
	}
	// Retain a bounded number of finished snapshots in memory. SQLite keeps all
	// persisted history; active tasks are never evicted.
	if len(m.tasks) >= 16 {
		oldID := ""
		oldTime := ""
		for k, t := range m.tasks {
			finished := false
			select {
			case <-t.done:
				finished = true
			default:
			}
			if finished && (oldID == "" || t.data.StartedAt < oldTime) {
				oldID = k
				oldTime = t.data.StartedAt
			}
		}
		if oldID != "" {
			delete(m.tasks, oldID)
		} else {
			m.mu.Unlock()
			return "", errors.New("任务记录正在写入，请稍后重试")
		}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	t := &task{cancel: cancel, done: make(chan struct{}), data: Session{ID: id, Kind: kind, Target: target, State: "running", StartedAt: time.Now().Format(time.RFC3339Nano), Config: string(encoded), Samples: []ping.Sample{}, Hops: []mtr.Hop{}, RouteChanges: []mtr.RouteChange{}, SizeResults: []probeops.SizeResult{}, SweepResults: []probeops.SweepResult{}}}
	m.tasks[id] = t
	m.wg.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.wg.Done()
		defer close(t.done)
		defer cancel()
		update := func(fn func(*Session)) { m.mu.Lock(); fn(&t.data); m.mu.Unlock() }
		err := run(ctx, update)
		m.mu.Lock()
		t.data.State = "completed"
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			t.data.State = "cancelled"
		} else if err != nil {
			t.data.State = "failed"
			t.data.Error = err.Error()
		}
		t.data.FinishedAt = time.Now().Format(time.RFC3339Nano)
		t.data.RetainedSamples = len(t.data.Samples)
		copy := clone(t.data)
		m.mu.Unlock()
		if m.store != nil {
			payload, e := json.Marshal(copy)
			if e == nil {
				e = m.store.SaveSession(storage.Record{ID: id, Kind: kind, Target: target, State: copy.State, StartedAt: copy.StartedAt, FinishedAt: copy.FinishedAt, Payload: string(payload)})
			}
			if e != nil {
				update(func(s *Session) { s.StorageWarning = "历史保存失败：" + e.Error() })
			}
		}
	}()
	return id, nil
}
func clone(s Session) Session {
	s.Playback = append([]MTRFrame(nil), s.Playback...)
	for i := range s.Playback {
		s.Playback[i].Hops = append([]mtr.Hop(nil), s.Playback[i].Hops...)
	}
	if s.Kind == "ping" && s.Stats.Sent > 0 {
		s.MOS, s.Grade = monitor.MOS(s.Stats.AvgMs, s.Stats.JitterMs, s.Stats.LossPct)
		if s.Stats.Received == 0 {
			s.MOS, s.Grade = 1, "严重影响业务"
		}
	}
	s.Samples = append([]ping.Sample{}, s.Samples...)
	for i := range s.Samples {
		s.Samples[i].Answers = append([]string(nil), s.Samples[i].Answers...)
	}
	s.Hops = append([]mtr.Hop{}, s.Hops...)
	s.RouteChanges = append([]mtr.RouteChange{}, s.RouteChanges...)
	s.SizeResults = append([]probeops.SizeResult{}, s.SizeResults...)
	s.SweepResults = append([]probeops.SweepResult{}, s.SweepResults...)
	if s.MTUResult != nil {
		r := *s.MTUResult
		r.Trials = append([]probeops.MTUTrial{}, r.Trials...)
		s.MTUResult = &r
	}
	return s
}
func (m *Manager) StartPing(c ping.Config) (string, error) {
	c = c.Normalize()
	if err := ping.Validate(c); err != nil {
		return "", err
	}
	return m.start("ping", c.Target, c, func(ctx context.Context, update updateFn) error {
		return ping.Run(ctx, c, func(p ping.Sample, stats ping.Stats) {
			explanation := diag.ExplanationForResult(p.Status, p.Code, p.HTTPStatus)
			p.Cause = explanation.Cause
			p.Advice = explanation.Advice
			update(func(s *Session) {
				s.Samples = append(s.Samples, p)
				if len(s.Samples) > MaxSamples {
					s.Samples = append([]ping.Sample(nil), s.Samples[len(s.Samples)-MaxSamples:]...)
					s.Truncated = true
				}
				s.Stats = stats
				s.RetainedSamples = len(s.Samples)
			})
		})
	})
}
func (m *Manager) StartMTR(c mtr.Config) (string, error) {
	c = c.Normalize()
	if err := mtr.Validate(c); err != nil {
		return "", err
	}
	return m.start("mtr", c.Target, c, func(ctx context.Context, update updateFn) error {
		return mtr.Run(ctx, c, func(p mtr.Snapshot) {
			update(func(s *Session) {
				s.Hops = append([]mtr.Hop{}, p.Hops...)
				s.Round = p.Round
				s.RouteChanges = append([]mtr.RouteChange{}, p.RouteChanges...)
				s.LoopDetected = p.LoopDetected
				if p.Complete {
					if len(s.Playback) >= 360 {
						s.Playback = s.Playback[1:]
					}
					s.Playback = append(s.Playback, MTRFrame{Round: p.Round, Time: p.Time, Hops: append([]mtr.Hop(nil), p.Hops...)})
				}
			})
		})
	})
}
func (m *Manager) StartMTU(c probeops.MTUConfig) (string, error) {
	c = c.Normalize()
	if err := probeops.ValidateMTU(c); err != nil {
		return "", err
	}
	return m.start("mtu", c.Target, c, func(ctx context.Context, update updateFn) error {
		r, err := probeops.RunMTU(ctx, c, func(r probeops.MTUResult) { update(func(s *Session) { copy := r; s.MTUResult = &copy }) })
		update(func(s *Session) { s.MTUResult = &r })
		return err
	})
}
func (m *Manager) StartSizeSweep(c probeops.SizeConfig) (string, error) {
	c = c.Normalize()
	if err := probeops.ValidateSize(c); err != nil {
		return "", err
	}
	return m.start("size", c.Target, c, func(ctx context.Context, update updateFn) error {
		return probeops.RunSize(ctx, c, func(r probeops.SizeResult) { update(func(s *Session) { s.SizeResults = append(s.SizeResults, r) }) })
	})
}
func (m *Manager) StartSweep(c probeops.SweepConfig) (string, error) {
	c = c.Normalize()
	if err := probeops.ValidateSweep(c); err != nil {
		return "", err
	}
	targets, _ := probeops.ParseTargets(c.Targets)
	return m.start("sweep", fmt.Sprintf("%d 个地址", len(targets)), c, func(ctx context.Context, update updateFn) error {
		positions := map[string]int{}
		return probeops.RunSweep(ctx, c, func(r probeops.SweepResult) {
			update(func(s *Session) {
				if index, ok := positions[r.Address]; ok {
					s.SweepResults[index] = r
					return
				}
				positions[r.Address] = len(s.SweepResults)
				s.SweepResults = append(s.SweepResults, r)
				s.Stats.Sent++
				if r.Online {
					s.Stats.Received++
				}
				s.Stats.Lost = s.Stats.Sent - s.Stats.Received
				s.Stats.LossPct = float64(s.Stats.Lost) * 100 / float64(s.Stats.Sent)
			})
		})
	})
}
func (m *Manager) Get(id string) (Session, error) {
	m.mu.Lock()
	t, ok := m.tasks[id]
	if ok {
		s := clone(t.data)
		m.mu.Unlock()
		return s, nil
	}
	m.mu.Unlock()
	return m.GetHistory(id)
}
func (m *Manager) GetHistory(id string) (Session, error) {
	if m.store == nil {
		return Session{}, errors.New("本地历史数据库不可用")
	}
	r, err := m.store.GetSession(id)
	if err != nil {
		return Session{}, err
	}
	var s Session
	err = json.Unmarshal([]byte(r.Payload), &s)
	return s, err
}
func (m *Manager) ListHistory() ([]storage.Record, error) {
	if m.store == nil {
		return nil, errors.New("本地历史数据库不可用")
	}
	return m.store.ListSessions(200)
}
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return errors.New("任务不存在或已从内存释放")
	}
	t.cancel()
	return nil
}

// Wait waits for persistence as well as workers; context cancellation does not
// destroy the session, so a caller can stop it explicitly and wait again.
func (m *Manager) Wait(ctx context.Context, id string) error {
	m.mu.Lock()
	t, ok := m.tasks[id]
	m.mu.Unlock()
	if !ok {
		return errors.New("任务不存在")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.done:
		return nil
	}
}
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	for _, t := range m.tasks {
		t.cancel()
	}
	m.mu.Unlock()
	m.wg.Wait()
}
