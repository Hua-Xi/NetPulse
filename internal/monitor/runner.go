package monitor

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/mtr"
	"netpulse/internal/ping"
)

const RetainSeconds = 3600

type Reading struct {
	Target  int     `json:"target"`
	Label   string  `json:"label"`
	Metrics Metrics `json:"metrics"`
	values  []float64
}
type Frame struct {
	Time     int64     `json:"time"`
	Readings []Reading `json:"readings"`
	Findings []string  `json:"findings"`
}
type Event struct {
	Time     int64  `json:"time"`
	Target   int    `json:"target"`
	Kind     string `json:"kind"`
	Message  string `json:"message"`
	Evidence string `json:"evidence,omitempty"`
}
type Bookmark struct {
	Time int64  `json:"time"`
	Note string `json:"note"`
}
type Comparison struct {
	Target int     `json:"target"`
	Label  string  `json:"label"`
	Before Metrics `json:"before"`
	After  Metrics `json:"after"`
}
type View struct {
	StartedAt int64          `json:"startedAt,omitempty"`
	Totals    []TargetTotals `json:"totals"`
	Workspace Workspace      `json:"workspace"`
	Running   bool           `json:"running"`
	Frames    []Frame        `json:"frames"`
	Events    []Event        `json:"events"`
	Marks     []Bookmark     `json:"marks"`
}
type Tracker struct {
	status map[int]string
	loss   map[int]int
	mac    map[int]string
}

func (t *Tracker) update(f Frame, w Workspace, neighbors map[string]string) []Event {
	if t.status == nil {
		t.status = map[int]string{}
		t.loss = map[int]int{}
		t.mac = map[int]string{}
	}
	events := []Event{}
	for _, r := range f.Readings {
		if r.Label != "主探测" {
			continue
		}
		i := r.Target
		m := r.Metrics
		if m.Loss > 0 {
			t.loss[i]++
		} else {
			t.loss[i] = 0
		}
		state := ""
		if t.loss[i] >= w.LossRounds {
			state = "loss"
		} else if m.Received > 0 && m.Max >= float64(w.SpikeMS) {
			state = "spike"
		}
		if state == "" && t.status[i] == "loss" && m.Loss > 0 {
			state = "loss"
		}
		if was := t.status[i]; state != was {
			if was != "" && state == "" {
				events = append(events, Event{Time: f.Time, Target: i, Kind: "recovered", Message: "响应已恢复到告警阈值内"})
			}
			if state == "loss" {
				events = append(events, Event{Time: f.Time, Target: i, Kind: state, Message: "连续采样轮出现丢包"})
			}
			if state == "spike" {
				events = append(events, Event{Time: f.Time, Target: i, Kind: state, Message: "延迟达到尖峰阈值"})
			}
			t.status[i] = state
		}
		if mac := neighbors[w.Targets[i].IP]; mac != "" {
			if old := t.mac[i]; old != "" && old != mac {
				events = append(events, Event{Time: f.Time, Target: i, Kind: "arp", Message: "本机 ARP 缓存中的 MAC 发生跳变，疑似 IP 冲突"})
			}
			t.mac[i] = mac
		}
	}
	return events
}

func Findings(frames []Frame, w Workspace) []string {
	out := []string{}
	if len(frames) == 0 {
		return out
	}
	last := frames[len(frames)-1]
	lost := map[string]int{}
	abnormal := map[string]int{}
	for _, r := range last.Readings {
		if r.Label == "主探测" && r.Metrics.Loss > 0 {
			lost[w.Targets[r.Target].Group]++
		}
	}
	for g, n := range lost {
		if n >= 2 && g != "未分组" {
			out = append(out, g+" 同秒多设备丢包，疑似区域交换机或对应光纤故障")
		}
	}
	sort.Strings(out)
	core := false
	for i := len(frames) - 1; i >= 0; i-- {
		f := frames[i]
		if last.Time-f.Time > 10 {
			break
		}
		for _, r := range f.Readings {
			if r.Label != "主探测" || r.Metrics.Received == 0 || max(r.Metrics.Jitter, r.Metrics.Median) < float64(w.SpikeMS) {
				continue
			}
			t := w.Targets[r.Target]
			if t.Role == "core" {
				core = true
				continue
			}
			if t.Group != "未分组" {
				if _, recorded := abnormal[t.Group]; !recorded {
					abnormal[t.Group] = int(f.Time)
				}
			}
		}
	}
	different := map[int]bool{}
	for _, sec := range abnormal {
		different[sec] = true
	}
	if core && len(abnormal) >= 2 && len(different) >= 2 {
		out = append(out, "跨区域错峰抖动且汇聚/核心同时段异常，疑似汇聚过载或二层泛洪")
	}
	if len(out) == 0 {
		signals := map[string]Metrics{}
		for _, r := range last.Readings {
			t := w.Targets[r.Target]
			if t.Role != "" {
				signals[t.Role] = r.Metrics
			}
		}
		bad := func(k string) bool {
			m := signals[k]
			return m.Sent > 0 && (m.Loss > 0 || m.Median >= float64(w.SpikeMS))
		}
		switch {
		case bad("gateway"):
			out = append(out, "默认网关响应异常，先检查本机到网关链路")
		case bad("lan-dns") && !bad("wan-dns"):
			out = append(out, "内网 DNS 异常，检查解析服务与访问路径")
		case bad("wan-dns") && !bad("lan-dns"):
			out = append(out, "公网 DNS 探测异常，检查出口或 DNS 访问策略")
		case bad("destination"):
			out = append(out, "指定目标响应异常，检查目标路径与服务")
		}
	}
	return out
}

func Compare(frames []Frame, at int64, minutes int) []Comparison {
	if minutes < 1 || minutes > 30 {
		return nil
	}
	by := map[string]*Comparison{}
	before := map[string][]float64{}
	after := map[string][]float64{}
	window := int64(minutes * 60)
	for _, f := range frames {
		if f.Time < at-window || f.Time >= at+window {
			continue
		}
		for _, r := range f.Readings {
			k := fmt.Sprintf("%02d/%s", r.Target, r.Label)
			if by[k] == nil {
				by[k] = &Comparison{Target: r.Target, Label: r.Label}
			}
			if f.Time < at {
				before[k] = append(before[k], r.values...)
			} else {
				after[k] = append(after[k], r.values...)
			}
		}
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	result := []Comparison{}
	for _, k := range keys {
		v := by[k]
		v.Before = Measure(before[k])
		v.After = Measure(after[k])
		result = append(result, *v)
	}
	return result
}

type Runner struct {
	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
	view   View
	probe  func(context.Context, ping.Config, int) ping.Sample
	arp    func(context.Context) (map[string]string, error)
	alert  func(context.Context, string, bool, bool) error
	dir    string
	closed bool
}

func New(ctx context.Context, dir string, alert func(context.Context, string, bool, bool) error) *Runner {
	return &Runner{ctx: ctx, probe: ping.Probe, arp: envcheck.ARP, dir: dir, alert: alert}
}
func (r *Runner) Start(w Workspace) error {
	w, err := w.Normalize()
	if err != nil {
		return err
	}
	if w.Camera {
		for _, t := range w.Targets {
			if net.ParseIP(t.IP).To4() == nil {
				return errors.New("摄像头 DF 专查仅支持 IPv4")
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.view.Running {
		return errors.New("监控正在运行或已经关闭")
	}
	ctx, cancel := context.WithCancel(r.ctx)
	r.cancel = cancel
	r.done = make(chan struct{})
	r.view = View{StartedAt: time.Now().UnixMilli(), Totals: make([]TargetTotals, len(w.Targets)), Workspace: w, Running: true, Frames: []Frame{}, Events: []Event{}, Marks: []Bookmark{}}
	go r.run(ctx, w, r.done)
	return nil
}
func (r *Runner) Stop() {
	r.mu.Lock()
	if r.cancel != nil {
		r.cancel()
	}
	done := r.done
	r.mu.Unlock()
	if done != nil {
		<-done
	}
}
func (r *Runner) Close() { r.mu.Lock(); r.closed = true; r.mu.Unlock(); r.Stop() }
func (r *Runner) View(since int64) View {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.view
	i := sort.Search(len(v.Frames), func(i int) bool { return v.Frames[i].Time > since })
	v.Totals = append([]TargetTotals(nil), v.Totals...)
	v.Frames = append([]Frame{}, v.Frames[i:]...)
	v.Events = append([]Event{}, v.Events...)
	v.Marks = append([]Bookmark{}, v.Marks...)
	v.Workspace.Targets = append([]Target{}, v.Workspace.Targets...)
	return v
}
func (r *Runner) Mark(note string) (Bookmark, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.view.Running || len(note) > 240 {
		return Bookmark{}, errors.New("请在监控期间添加不超过240字节的标记")
	}
	m := Bookmark{Time: time.Now().Unix() + 1, Note: note}
	r.view.Marks = append(r.view.Marks, m)
	if len(r.view.Marks) > 128 {
		r.view.Marks = r.view.Marks[1:]
	}
	return m, nil
}
func (r *Runner) Comparison(at int64, minutes int) []Comparison {
	r.mu.Lock()
	defer r.mu.Unlock()
	return Compare(r.view.Frames, at, minutes)
}
func (r *Runner) Privacy(enabled bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.view.Workspace.Privacy = enabled
}

type plan struct {
	index   int
	label   string
	config  ping.Config
	count   int
	spacing time.Duration
}

func plans(w Workspace) []plan {
	out := []plan{}
	dnsName := "example.com"
	for _, t := range w.Targets {
		if t.Protocol == "https" && net.ParseIP(t.IP) == nil {
			dnsName = t.IP
			break
		}
	}
	for i, t := range w.Targets {
		c := ping.Config{Target: t.IP, Address: t.IP, Protocol: t.Protocol, Port: t.Port, TimeoutMS: 700, DNSName: dnsName}
		if t.Protocol == "https" {
			c.Protocol = "http"
			c.Address = ""
			c.Target = "https://" + net.JoinHostPort(t.IP, fmt.Sprint(t.Port)) + "/"
		}
		n := 1
		if t.Protocol == "icmp" {
			c.Size = w.Payload
			c.DF = net.ParseIP(t.IP).To4() != nil
			n = w.Burst
		}
		if w.Camera {
			c.Protocol = "icmp"
			c.Size = 1400
			c.DF = true
			n = max(2, w.Burst)
		}
		out = append(out, plan{index: i, label: "主探测", config: c, count: n})
		if w.Camera {
			small := c
			small.Size = 64
			tcp := c
			tcp.Protocol = "tcp"
			tcp.Size = 0
			tcp.DF = false
			if tcp.Port == 0 {
				tcp.Port = 554
			}
			out = append(out,
				plan{index: i, label: "64B", config: small, count: 1},
				plan{index: i, label: "TCP", config: tcp, count: 1},
				plan{index: i, label: "1400B 高频", config: c, count: 6, spacing: 50 * time.Millisecond},
			)
		}
	}
	return out
}

func (r *Runner) collect(ctx context.Context, p []plan, second int64) Frame {
	f := Frame{Time: second, Readings: make([]Reading, len(p))}
	var wg sync.WaitGroup
	for i, job := range p {
		f.Readings[i] = Reading{Target: job.index, Label: job.label, values: make([]float64, job.count)}
		for k := 0; k < job.count; k++ {
			wg.Add(1)
			go func(i, k int, job plan) {
				defer wg.Done()
				if wait := time.Duration(k) * job.spacing; wait > 0 {
					timer := time.NewTimer(wait)
					defer timer.Stop()
					select {
					case <-ctx.Done():
						return
					case <-timer.C:
					}
				}
				f.Readings[i].values[k] = value(r.probe(ctx, job.config, k+1))
			}(i, k, job)
		}
	}
	wg.Wait()
	for i := range f.Readings {
		f.Readings[i].Metrics = Measure(f.Readings[i].values)
	}
	return f
}

func (r *Runner) run(ctx context.Context, w Workspace, done chan struct{}) {
	evidence := make(chan Event, 1)
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		for e := range evidence {
			if ctx.Err() != nil {
				return
			}
			if r.alert != nil && (w.Toast || w.Sound) {
				if err := r.alert(ctx, e.Message, w.Toast, w.Sound); err != nil && ctx.Err() == nil {
					r.annotate(e, " · Windows 通知未送达："+err.Error(), "")
				}
			}
			if !w.Evidence || e.Kind == "recovered" {
				continue
			}
			view := r.View(0)
			path, err := r.writeEvidence(ctx, view, e)
			if err != nil {
				r.annotate(e, " · 证据保存失败："+err.Error(), path)
			} else {
				r.annotate(e, "", path)
			}
		}
	}()
	defer func() {
		close(evidence)
		<-workerDone
		r.mu.Lock()
		r.view.Running = false
		close(done)
		r.mu.Unlock()
	}()
	p := plans(w)
	tracker := Tracker{}
	prior := make(map[int]float64)
	for {
		next := time.Now().Truncate(time.Second).Add(time.Second)
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		f := r.collect(ctx, p, next.Unix())
		if ctx.Err() != nil {
			return
		}
		stitchJitter(f.Readings, prior)
		var neighbors map[string]string
		if f.Time%2 == 0 {
			neighbors, _ = r.arp(ctx)
		}
		r.mu.Lock()
		accumulate(r.view.Totals, f)
		r.view.Frames = append(r.view.Frames, f)
		f.Findings = Findings(r.view.Frames, w)
		r.view.Frames[len(r.view.Frames)-1] = f
		if len(r.view.Frames) > RetainSeconds {
			r.view.Frames = r.view.Frames[1:]
		}
		ev := tracker.update(f, w, neighbors)
		r.view.Events = append(r.view.Events, ev...)
		if len(r.view.Events) > 256 {
			r.view.Events = r.view.Events[len(r.view.Events)-256:]
		}
		r.mu.Unlock()
		for _, e := range ev {
			if !w.Toast && !w.Sound && (!w.Evidence || e.Kind == "recovered") {
				continue
			}
			select {
			case evidence <- e:
			default:
				r.annotate(e, " · 已并入同批告警，完整事件仍保留", "")
			}
		}
	}
}

// Include the previous round's last response so single-packet streams still
// show second-to-second jitter. Window comparisons use their own raw samples.
func stitchJitter(readings []Reading, prior map[int]float64) {
	for i := range readings {
		r := &readings[i]
		if r.Metrics.Received == 0 {
			continue
		}
		last, hasLast := prior[i]
		total, sum := 0.0, 0.0
		edges := 0
		for _, value := range r.values {
			if value < 0 {
				continue
			}
			if hasLast {
				total += math.Abs(last - value)
				edges++
			}
			last, hasLast = value, true
			sum += value
		}
		prior[i] = last
		if edges > 0 {
			r.Metrics.Jitter = round(total / float64(edges))
			r.Metrics.MOS, r.Metrics.Grade = MOS(sum/float64(r.Metrics.Received), r.Metrics.Jitter, r.Metrics.Loss)
		}
	}
}
func (r *Runner) annotate(e Event, suffix, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.view.Events {
		old := &r.view.Events[i]
		if old.Time == e.Time && old.Kind == e.Kind && old.Target == e.Target {
			old.Message += suffix
			if path != "" {
				old.Evidence = path
			}
			return
		}
	}
}

func (r *Runner) writeEvidence(ctx context.Context, view View, e Event) (string, error) {
	root := filepath.Join(r.dir, "evidence")
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	prefix := filepath.Join(root, fmt.Sprintf("NetPulse-%d-%d-%s", e.Time, e.Target, e.Kind))
	if err := WritePNG(prefix+".png", view.Frames, e.Target, e.Time, view.Marks); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	var last mtr.Snapshot
	err := mtr.Run(ctx, mtr.Config{Target: view.Workspace.Targets[e.Target].IP, Count: 1, MaxHops: 20, TimeoutMS: 350}, func(s mtr.Snapshot) { last = s })
	return prefix + ".png", saveTrace(prefix+".json", last, err, view.Workspace.Privacy)
}
