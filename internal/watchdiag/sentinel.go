// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxEvents = 1441 // One day of worst-case flapping, also bounds manual sessions.
type SentinelConfig struct {
	Targets  []Target `json:"targets"`
	Hours    int      `json:"hours"`
	Interval int      `json:"interval"`
}
type TargetStats struct {
	Target
	Attempts, Lost, Unknown int
	P95                     float64
}
type GroupOverlap struct {
	Groups      string
	First, Last int64
	Rounds      int
}
type Incident struct {
	Overlaps               []GroupOverlap
	Number                 int
	Start, Last, Recovered int64
	Devices, Groups, Sync  []string
	Peak, PeakLoss         float64
}
type SentinelView struct {
	Site, Source   string
	Config         SentinelConfig
	Running        bool
	Started, Ended int64
	Rounds, Total  int
	Stats          []TargetStats
	Events         []Incident `json:",omitempty"`
	Note           string
}
type window struct {
	values [60]float64
	n, pos int
}

func (w *window) add(v float64) {
	w.values[w.pos] = v
	w.pos = (w.pos + 1) % len(w.values)
	w.n = min(w.n+1, len(w.values))
}
func (w *window) percentile(p float64) float64 {
	if w.n == 0 {
		return 0
	}
	v := w.values
	sort.Float64s(v[:w.n])
	return v[int(math.Ceil(float64(w.n)*p))-1]
}

type collector struct {
	SentinelView
	healthy, latency []window
	active           map[string]bool
}

func newCollector(site, source string, c SentinelConfig, at time.Time) *collector {
	s := &collector{SentinelView: SentinelView{Site: site, Source: source, Config: c, Running: true, Started: at.UnixMilli()}, healthy: make([]window, len(c.Targets)), latency: make([]window, len(c.Targets)), active: map[string]bool{}}
	for _, t := range c.Targets {
		s.Stats = append(s.Stats, TargetStats{Target: t})
	}
	return s
}
func unique(a []string, s string) []string {
	if !slices.Contains(a, s) {
		return append(a, s)
	}
	return a
}

// observe returns true only when the last incident needs a disk checkpoint.
func (s *collector) observe(at time.Time, f Frame) bool {
	s.Rounds++
	ms := at.UnixMilli()
	affected := []string{}
	groups := []string{}
	peak := 0.
	lost, valid := 0, 0
	for i, p := range f {
		t := &s.Stats[i]
		if p.Unknown {
			t.Unknown++
			continue
		}
		valid++
		t.Attempts++
		baseline := s.healthy[i].percentile(.5)
		spike := p.OK && s.healthy[i].n > 0 && p.RTT > 80 && p.RTT > 3*baseline
		if p.OK {
			s.latency[i].add(p.RTT)
			t.P95 = s.latency[i].percentile(.95)
			if !spike {
				s.healthy[i].add(p.RTT)
			}
		} else {
			lost++
			t.Lost++
		}
		if !p.OK || spike {
			s.active[t.IP] = true
			affected = append(affected, t.IP)
			groups = unique(groups, t.Group)
			if p.OK {
				peak = max(peak, p.RTT)
			}
		} else {
			delete(s.active, t.IP)
		}
	}
	var e *Incident
	if len(s.Events) > 0 {
		e = &s.Events[len(s.Events)-1]
	}
	if len(affected) == 0 {
		if e != nil && e.Recovered == 0 && len(s.active) == 0 {
			e.Recovered = ms
			return true
		}
		return false
	}
	fresh := e == nil || (e.Recovered != 0 && ms/60000 != e.Last/60000)
	if fresh {
		s.Total++
		if len(s.Events) == maxEvents {
			s.Events = s.Events[1:]
		}
		s.Events = append(s.Events, Incident{Start: ms, Number: s.Total})
		e = &s.Events[len(s.Events)-1]
	}
	checkpoint := fresh || e.Recovered != 0 || ms/60000 != e.Last/60000
	for _, ip := range affected {
		e.Devices = unique(e.Devices, ip)
	}
	for _, g := range groups {
		e.Groups = unique(e.Groups, g)
	}
	if len(groups) > 1 {
		sort.Strings(groups)
		pair := strings.Join(groups, " + ")
		e.Sync = unique(e.Sync, pair)
		k := slices.IndexFunc(e.Overlaps, func(x GroupOverlap) bool { return x.Groups == pair })
		if k < 0 {
			k = len(e.Overlaps)
			e.Overlaps = append(e.Overlaps, GroupOverlap{Groups: pair, First: ms})
			checkpoint = true
		}
		e.Overlaps[k].Last = ms
		e.Overlaps[k].Rounds++
	}
	e.Peak = max(e.Peak, peak)
	e.PeakLoss = max(e.PeakLoss, 100*float64(lost)/float64(valid))
	e.Last = ms
	e.Recovered = 0
	return checkpoint
}

type Sentinel struct {
	mu        sync.Mutex
	restored  *SentinelView
	collector *collector
	cancel    context.CancelFunc
	done      chan struct{}
	closed    bool
}

func sentinelDir(root, site string) string {
	sum := sha256.Sum256([]byte(site))
	return filepath.Join(root, fmt.Sprintf("sentinel-%x", sum[:8]))
}
func writeJSON(path string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(filepath.Dir(path), ".checkpoint-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(b); e == nil {
		e = tmp.Close()
	} else {
		tmp.Close()
	}
	if e != nil {
		return e
	}
	return os.Rename(tmp.Name(), path)
}
func meta(dir string, s SentinelView) error {
	s.Events = nil
	return writeJSON(filepath.Join(dir, "latest.json"), s)
}
func slot(dir string, n int) string {
	return filepath.Join(dir, fmt.Sprintf("event-%04d.json", (n-1)%maxEvents))
}

type savedEvent struct {
	Session int64
	Event   Incident
}

func (m *Sentinel) Start(root, site, source string, c SentinelConfig, echo Echo) error {
	if e := validTargets(c.Targets); e != nil {
		return e
	}
	if len(c.Targets) > 12 || !PrivateIP(source) || root == "" || echo == nil {
		return errors.New("哨兵需要现场网卡与 1–12 个不同目标")
	}
	if c.Interval == 0 {
		c.Interval = 5
	}
	if c.Interval < 1 || c.Interval > 300 || (c.Hours != 0 && c.Hours != 8 && c.Hours != 12 && c.Hours != 24) {
		return errors.New("间隔须为 1–300 秒，时长请选择 8、12、24 小时或手动停止")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.cancel != nil {
		return errors.New("哨兵已在运行或正在关闭")
	}
	dir := sentinelDir(root, site)
	if e := os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	m.restored = nil
	s := newCollector(site, source, c, time.Now())
	if e := meta(dir, s.SentinelView); e != nil {
		return e
	}
	var ctx context.Context
	var cancel context.CancelFunc
	if c.Hours == 0 {
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(c.Hours)*time.Hour)
	}
	done := make(chan struct{})
	m.cancel, m.done, m.collector = cancel, done, s
	go func() {
		defer cancel()
		defer close(done)
		ticker := time.NewTicker(time.Duration(c.Interval) * time.Second)
		defer ticker.Stop()
		for ctx.Err() == nil {
			at := time.Now()
			frame := probeRound(ctx, c.Targets, echo)
			if ctx.Err() != nil {
				break
			}
			m.mu.Lock()
			dirty := s.observe(at, frame)
			var err error
			if dirty {
				e := s.Events[len(s.Events)-1]
				err = writeJSON(slot(dir, e.Number), savedEvent{s.Started, e})
				if err == nil {
					err = meta(dir, s.SentinelView)
				}
			}
			if err != nil {
				s.Note = "事件无法写入磁盘，值守已停止：" + err.Error()
			}
			m.mu.Unlock()
			if err != nil {
				break
			}
			select {
			case <-ctx.Done():
			case <-ticker.C:
			}
		}
		m.mu.Lock()
		s.Running = false
		s.Ended = time.Now().UnixMilli()
		if len(s.Events) > 0 {
			e := s.Events[len(s.Events)-1]
			if err := writeJSON(slot(dir, e.Number), savedEvent{s.Started, e}); err != nil {
				s.Note = "末次事件写入失败：" + err.Error()
			}
		}
		if err := meta(dir, s.SentinelView); err != nil {
			s.Note = "值守摘要写入失败：" + err.Error()
		}
		m.cancel = nil
		m.mu.Unlock()
	}()
	return nil
}
func (m *Sentinel) Stop(closing bool) {
	m.mu.Lock()
	if closing {
		m.closed = true
	}
	cancel, done := m.cancel, m.done
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
func (m *Sentinel) Activity() (int64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.collector != nil {
		return m.collector.Started, m.collector.Running
	}
	return 0, false
}
func cloneView(v SentinelView) SentinelView {
	v.Stats = slices.Clone(v.Stats)
	v.Events = slices.Clone(v.Events)
	for i := range v.Events {
		e := &v.Events[i]
		e.Devices = slices.Clone(e.Devices)
		e.Groups = slices.Clone(e.Groups)
		e.Sync = slices.Clone(e.Sync)
		e.Overlaps = slices.Clone(e.Overlaps)
	}
	return v
}
func (m *Sentinel) View(root, site, source string) (SentinelView, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s := m.collector; s != nil && s.Site == site {
		if s.Source != source {
			return SentinelView{}, nil
		}
		return cloneView(s.SentinelView), nil
	}
	if m.restored != nil && m.restored.Site == site && m.restored.Source == source {
		return cloneView(*m.restored), nil
	}
	dir := sentinelDir(root, site)
	b, e := os.ReadFile(filepath.Join(dir, "latest.json"))
	var v SentinelView
	if os.IsNotExist(e) {
		return v, nil
	}
	if e != nil {
		return v, e
	}
	if e = json.Unmarshal(b, &v); e != nil {
		return v, e
	}
	if v.Source != source || v.Site != site {
		return SentinelView{}, nil
	}
	if v.Running {
		v.Note = "上次值守中断，显示最后一次落盘的事件与计数"
		v.Running = false
	}
	for i := max(1, v.Total-maxEvents+1); i <= v.Total; i++ {
		b, e = os.ReadFile(slot(dir, i))
		if e != nil {
			return v, e
		}
		var rec savedEvent
		if e = json.Unmarshal(b, &rec); e != nil {
			return v, e
		}
		if rec.Session == v.Started && rec.Event.Number == i {
			v.Events = append(v.Events, rec.Event)
		}
	}
	m.restored = &v
	return cloneView(v), nil
}
