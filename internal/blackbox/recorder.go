// Package blackbox keeps site-local, bounded runs of like observations in SQLite.
package blackbox

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	_ "modernc.org/sqlite"
	"net/netip"
	"net/url"
	"netpulse/internal/ping"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Targets   []string `json:"targets"`
	Interval  int      `json:"interval"`
	Days      int      `json:"days"`
	Threshold float64  `json:"threshold"`
}
type Status struct {
	Mode    string `json:"mode"`
	Config  Config `json:"config"`
	Updated int64  `json:"updated"`
	Error   string `json:"error"`
}
type Event struct {
	Snapshot *Snapshot `json:"snapshot,omitempty"`
	Start    int64     `json:"start"`
	End      int64     `json:"end"`
	Target   string    `json:"target"`
	Kind     string    `json:"kind"`
	Rounds   int       `json:"rounds"`
	Peak     float64   `json:"peakMs"`
	Loss     float64   `json:"lossPercent"`
}
type Recorder struct {
	db           *sql.DB
	mu           sync.Mutex
	cancel       context.CancelFunc
	done         chan struct{}
	closed       bool
	hasSnapshots bool
}

func Open(dir string, readonly bool) (*Recorder, error) {
	p, e := filepath.Abs(filepath.Join(dir, "blackbox.db"))
	if e != nil {
		return nil, e
	}
	p = filepath.ToSlash(p)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := u.Query()
	q.Add("_pragma", "busy_timeout(3000)")
	if readonly {
		q.Set("mode", "ro")
	} else {
		q.Add("_pragma", "journal_mode(WAL)")
	}
	u.RawQuery = q.Encode()
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	r := &Recorder{db: db}
	if !readonly {
		_, e = db.Exec(`CREATE TABLE IF NOT EXISTS state(id INTEGER PRIMARY KEY,body TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS spans(id INTEGER PRIMARY KEY, target TEXT, kind TEXT, first INTEGER,last INTEGER,rounds INTEGER,peak REAL,loss REAL);
 CREATE TABLE IF NOT EXISTS fault_snapshots(span_id INTEGER PRIMARY KEY, body TEXT NOT NULL); CREATE INDEX IF NOT EXISTS spans_time ON spans(last); CREATE INDEX IF NOT EXISTS spans_target ON spans(target,id);`)
	}
	if e != nil {
		db.Close()
		return nil, e
	}
	var n int
	if e = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='fault_snapshots'").Scan(&n); e != nil {
		db.Close()
		return nil, e
	}
	r.hasSnapshots = n > 0
	return r, nil
}
func (c *Config) normalize() error {
	if c.Interval == 0 {
		c.Interval = 10
	}
	if c.Days == 0 {
		c.Days = 7
	}
	if c.Threshold == 0 {
		c.Threshold = 120
	}
	if len(c.Targets) < 1 || len(c.Targets) > 8 || c.Interval < 5 || c.Interval > 30 || c.Days < 1 || c.Days > 30 || math.IsNaN(c.Threshold) || c.Threshold < 1 || c.Threshold > 5000 {
		return errors.New("请选择 1–8 个单播 IP、5–30 秒间隔、1–30 天与 1–5000 ms 阈值")
	}
	// The recorder owns its targets while the caller can reuse the same configuration.
	c.Targets = append([]string(nil), c.Targets...)
	seen := map[string]bool{}
	for i, v := range c.Targets {
		a, e := netip.ParseAddr(strings.TrimSpace(v))
		if e != nil || a.IsMulticast() || a.IsUnspecified() || a.String() == "255.255.255.255" || seen[a.String()] {
			return errors.New("目标须为互不重复的单播 IP")
		}
		c.Targets[i] = a.String()
		seen[a.String()] = true
	}
	return nil
}
func (r *Recorder) Status() (Status, error) {
	var s Status
	var b []byte
	e := r.db.QueryRow("SELECT body FROM state WHERE id=1").Scan(&b)
	if errors.Is(e, sql.ErrNoRows) {
		return Status{Mode: "stopped"}, nil
	}
	if e != nil {
		return s, e
	}
	e = json.Unmarshal(b, &s)
	if s.Mode == "running" && time.Now().Unix()-s.Updated > int64(2*s.Config.Interval+15) {
		s.Mode = "stale"
	}
	return s, e
}
func (r *Recorder) set(s Status) error {
	s.Updated = time.Now().Unix()
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	_, e = r.db.Exec("INSERT OR REPLACE INTO state VALUES(1,?)", b)
	return e
}
func (r *Recorder) Start(parent context.Context, c Config) error {
	if e := c.normalize(); e != nil {
		return e
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.cancel != nil {
		return errors.New("记录仪运行中或正在退出")
	}
	s := Status{Config: c, Mode: "running"}
	if e := r.set(s); e != nil {
		return e
	}
	ctx, cancel := context.WithCancel(parent)
	r.cancel = cancel
	r.done = make(chan struct{})
	go r.loop(ctx, s, r.done)
	return nil
}
func (r *Recorder) stop(mode string) error {
	if r.cancel != nil {
		r.cancel()
		<-r.done
		r.cancel = nil
	}
	s, e := r.Status()
	if e != nil {
		return e
	}
	s.Mode = mode
	return r.set(s)
}
func (r *Recorder) Stop(paused bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return errors.New("记录仪已关闭")
	}
	mode := "stopped"
	if paused {
		mode = "paused"
	}
	return r.stop(mode)
}
func (r *Recorder) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		if r.cancel != nil {
			_ = r.stop("stopped")
		}
		r.closed = true
		r.db.Close()
	}
}
func probe(ctx context.Context, ip string, threshold float64) Event {
	var samples []float64
	for i := 0; i < 3 && ctx.Err() == nil; i++ {
		s := ping.Probe(ctx, ping.Config{Target: ip, Protocol: "icmp", TimeoutMS: 700, TTL: 64, Size: 32}, i+1)
		if s.Status == "success" {
			samples = append(samples, s.RTTMs)
		}
	}
	return classify(ip, samples, threshold)
}
func classify(ip string, samples []float64, threshold float64) Event {
	v := Event{Target: ip, Kind: "正常"}
	minRTT := math.MaxFloat64
	for _, ms := range samples {
		v.Peak = math.Max(v.Peak, ms)
		minRTT = math.Min(minRTT, ms)
	}
	n := len(samples)
	v.Loss = math.Round(10000*float64(3-n)/3) / 100
	switch {
	case n == 0:
		v.Kind = "断线"
	case n < 3:
		v.Kind = "丢包"
	case v.Peak >= threshold:
		v.Kind = "高延迟"
	case v.Peak-minRTT >= 30:
		v.Kind = "抖动"
	}
	return v
}
func (r *Recorder) loop(ctx context.Context, s Status, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(time.Duration(s.Config.Interval) * time.Second)
	defer tick.Stop()
	for ctx.Err() == nil {
		v := make([]Event, len(s.Config.Targets))
		var wg sync.WaitGroup
		for i, ip := range s.Config.Targets {
			wg.Add(1)
			go func() { defer wg.Done(); v[i] = probe(ctx, ip, s.Config.Threshold) }()
		}
		wg.Wait()
		if ctx.Err() != nil {
			return
		}
		e := r.recordWithSnapshot(ctx, time.Now().Unix(), s.Config, v, captureSnapshot)
		if e != nil {
			s.Error = e.Error()
		} else {
			s.Error = ""
		}
		_ = r.set(s)
		select {
		case <-tick.C:
		case <-ctx.Done():
			return
		}
	}
}
func (r *Recorder) record(now int64, c Config, rows []Event) error {
	return r.recordWithSnapshot(context.Background(), now, c, rows, nil)
}
func (r *Recorder) recordWithSnapshot(ctx context.Context, now int64, c Config, rows []Event, capture func(context.Context) Snapshot) error {
	var needs []int64
	tx, e := r.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	cut := now - int64(c.Days)*86400
	if _, e = tx.Exec("DELETE FROM spans WHERE last < ?", cut); e != nil {
		return e
	}
	if _, e = tx.Exec("DELETE FROM fault_snapshots WHERE NOT EXISTS (SELECT 1 FROM spans WHERE spans.id=fault_snapshots.span_id)"); e != nil {
		return e
	}
	for _, v := range rows {
		var id, last int64
		var kind string
		e = tx.QueryRow("SELECT id,kind,last FROM spans WHERE target=? ORDER BY id DESC LIMIT 1", v.Target).Scan(&id, &kind, &last)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if kind == v.Kind && now >= last && now-last <= int64(c.Interval*2) && now/86400 == last/86400 {
			_, e = tx.Exec("UPDATE spans SET last=?,rounds=rounds+1,peak=max(peak,?),loss=max(loss,?) WHERE id=?", now, v.Peak, v.Loss, id)
		} else {
			var result sql.Result
			result, e = tx.Exec("INSERT INTO spans(target,kind,first,last,rounds,peak,loss) VALUES(?,?,?,?,1,?,?)", v.Target, v.Kind, now, now, v.Peak, v.Loss)
			if e == nil && capture != nil && (v.Kind == "断线" || v.Kind == "丢包") && (kind != v.Kind || now-last > int64(c.Interval*2)) {
				var nid int64
				nid, e = result.LastInsertId()
				needs = append(needs, nid)
			}
		}
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	if len(needs) > 0 {
		snapshot := capture(ctx)
		b, e := json.Marshal(snapshot)
		if e != nil {
			return e
		}
		for _, id := range needs {
			if _, e = r.db.ExecContext(ctx, "INSERT INTO fault_snapshots VALUES(?,?)", id, b); e != nil {
				return e
			}
		}
	}
	return nil
}
func (r *Recorder) Events(hours int) ([]Event, error) {
	return r.events(hours, -1)
}
func (r *Recorder) Recent(hours int) ([]Event, error) { return r.events(hours, 250) }
func (r *Recorder) events(hours, limit int) ([]Event, error) {
	out := []Event{}
	err := r.walk(hours, limit, func(v Event) error { out = append(out, v); return nil })
	return out, err
}
func (r *Recorder) walk(hours, limit int, visit func(Event) error) error {
	if hours != 24 && hours != 168 {
		return errors.New("时间范围为 24 小时或 7 天")
	}
	cut := time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
	expr := "NULL"
	if r.hasSnapshots {
		expr = "(SELECT body FROM fault_snapshots WHERE span_id=spans.id)"
	}
	rows, e := r.db.Query("SELECT first,last,target,kind,rounds,peak,loss,"+expr+" FROM spans WHERE last>=? AND kind!='正常' ORDER BY last DESC,id DESC LIMIT ?", cut, limit)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var v Event
		var b []byte
		if e = rows.Scan(&v.Start, &v.End, &v.Target, &v.Kind, &v.Rounds, &v.Peak, &v.Loss, &b); e != nil {
			return e
		}
		if len(b) > 0 {
			var snap Snapshot
			if e = json.Unmarshal(b, &snap); e != nil {
				return e
			}
			v.Snapshot = &snap
		}
		if err := visit(v); err != nil {
			return err
		}
	}
	return rows.Err()
}
