// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/nvrmetrics"
)

type Input struct {
	Adapter    int      `json:"adapter"`
	Source     string   `json:"source"`
	User       string   `json:"user"`
	Password   string   `json:"password"`
	Critical   string   `json:"critical"`
	Additional string   `json:"additional"`
	Remember   bool     `json:"remember"`
	Targets    []Target `json:"targets"`
}

type Device struct{ IP, Vendor, Kind, Name, URL, MAC, Model, Serial string }
type ObservedDevice struct {
	IP     string `json:"ip"`
	Kind   string `json:"kind"`
	Model  string `json:"model"`
	MAC    string `json:"mac"`
	Vendor string `json:"vendor"`
	Serial string `json:"serial"`
}
type Recorder struct {
	IP       string             `json:"ip"`
	Vendor   string             `json:"vendor"`
	Online   int                `json:"online"`
	Offline  int                `json:"offline"`
	DisksBad int                `json:"disksBad"`
	Streams  nvrmetrics.Summary `json:"streams"`
	Error    string             `json:"error,omitempty"`
}

type Result struct {
	Observations []ObservedDevice `json:"observations,omitempty"`
	Verdict      string           `json:"verdict"`
	Tone         string           `json:"tone"`
	Devices      int              `json:"devices"`
	Checked      int              `json:"checked"`
	Online       int              `json:"online"`
	Offline      int              `json:"offline"`
	DisksBad     int              `json:"disksBad"`
	LiveMbps     float64          `json:"liveMbps"`
	ConfigMbps   float64          `json:"configMbps"`
	HighStreams  int              `json:"highStreams"`
	Recorders    []Recorder       `json:"recorders"`
	Segment      Segment          `json:"segment"`
	Passive      string           `json:"passive"`
	Findings     []string         `json:"findings"`
	Actions      []string         `json:"actions"`
}

type Work struct {
	Scope    netip.Prefix
	Gateway  string
	Discover func(context.Context) ([]Device, error)
	Passive  func(context.Context) ([]string, error)
	Inspect  func(context.Context, Device, string, string) Recorder
	Echo     Echo
}

func extra(text string) (Device, error) {
	parts := strings.Fields(text)
	if len(parts) == 0 {
		return Device{}, nil
	}
	if len(parts) > 2 || !PrivateIP(parts[0]) {
		return Device{}, errors.New("额外 NVR 请填写局域网 IPv4，可在地址后加 hikvision 或 dahua")
	}
	d := Device{IP: parts[0], Kind: "录像机", Vendor: "hikvision"}
	if len(parts) == 2 {
		d.Vendor = strings.ToLower(parts[1])
	}
	if d.Vendor != "dahua" && d.Vendor != "hikvision" {
		return Device{}, errors.New("额外 NVR 品牌请选择 hikvision 或 dahua")
	}
	return d, nil
}

func (q Input) validate(work Work) error {
	if !work.Scope.IsValid() || !PrivateIP(work.Scope.Addr().String()) || work.Echo == nil {
		return errors.New("请选择有局域网 IPv4 的现场网卡")
	}
	if len(q.Targets) > 0 {
		return validTargets(q.Targets)
	}
	if strings.TrimSpace(q.User) == "" || len(q.User) > 128 || q.Password == "" || len(q.Password) > 512 {
		return errors.New("请填写已知的录像机账号和密码")
	}
	if q.Critical != "" && !PrivateIP(q.Critical) {
		return errors.New("关键业务 IP 须为局域网 IPv4")
	}
	if work.Discover == nil || work.Inspect == nil {
		return errors.New("当前环境无法执行录像机体检")
	}
	_, e := extra(q.Additional)
	return e
}

func cameraVendor(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "hikvision", "海康", "海康威视":
		return "hikvision"
	case "dahua", "大华":
		return "dahua"
	}
	return ""
}

func discoverTargets(scope netip.Prefix, found []Device, additional Device, critical, gateway string) ([]Device, []Target, []string) {
	addr := func(raw string) netip.Addr { ip, _ := netip.ParseAddr(raw); return ip }
	chosen := map[string]Device{}
	seen := map[string]bool{}
	conflicts := map[string]bool{}
	var findings []string
	for _, d := range found {
		if !PrivateIP(d.IP) || d.IP == scope.Addr().String() {
			continue
		}
		if seen[d.IP] {
			conflicts[d.IP] = true
		}
		seen[d.IP] = true
		if strings.Contains(d.Kind, "解码") && critical == "" {
			critical = d.IP
		}
		if !strings.Contains(d.Kind, "录像") && !strings.Contains(strings.ToUpper(d.Kind), "NVR") {
			continue
		}
		d.Vendor = cameraVendor(d.Vendor)
		if d.Vendor != "" && scope.Contains(addr(d.IP)) {
			chosen[d.IP] = d
		}
	}
	if additional.IP != "" {
		if old, ok := chosen[additional.IP]; ok {
			if old.Vendor != additional.Vendor && additional.Vendor == "dahua" {
				chosen[additional.IP] = additional
			}
		} else {
			chosen[additional.IP] = additional
		}
	}
	if len(conflicts) > 0 {
		findings = append(findings, "发现同一地址有多条设备身份，已跳过该地址的凭据请求。")
	}
	devices := []Device{}
	for ip, d := range chosen {
		if !conflicts[ip] {
			devices = append(devices, d)
		}
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].IP < devices[j].IP })
	targets := []Target{}
	add := func(ip, group string) {
		if !PrivateIP(ip) || ip == scope.Addr().String() || slices.ContainsFunc(targets, func(t Target) bool { return t.IP == ip }) {
			return
		}
		targets = append(targets, Target{IP: ip, Group: group})
	}
	add(critical, Platform)
	add(gateway, Platform)
	for _, d := range devices {
		group := Core
		if scope.Contains(addr(d.IP)) {
			group = Access
		}
		add(d.IP, group)
	}
	return devices, targets, findings
}

func pipeline(ctx context.Context, q Input, w Work, progress func(string)) (Result, error) {
	var result Result
	if len(q.Targets) > 0 {
		progress("分段 Ping 采样")
		result.Segment = Analyze(q.Targets, sample(ctx, q.Targets, w.Echo))
		return result, ctx.Err()
	}
	progress("发现局域网设备")
	phase, cancel := context.WithTimeout(ctx, 5200*time.Millisecond)
	var found []Device
	var scanErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); found, scanErr = w.Discover(phase) }()
	result.Passive = "本机未开启被动抓包能力，已跳过二层静听。"
	if w.Passive != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			findings, err := w.Passive(phase)
			if err == nil {
				result.Findings = findings
				result.Passive = "已在当前网卡静听 5 秒。"
			} else {
				result.Passive = "二层静听未完成。"
			}
		}()
	}
	wg.Wait()
	cancel()
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if scanErr != nil {
		result.Passive += " 设备发现未完成。"
	}
	result.Devices = len(found)
	for _, d := range found {
		result.Observations = append(result.Observations, ObservedDevice{d.IP, d.Kind, d.Model, d.MAC, d.Vendor, d.Serial})
	}
	additional, _ := extra(q.Additional)
	devices, targets, findings := discoverTargets(w.Scope, found, additional, q.Critical, w.Gateway)
	result.Findings = append(result.Findings, findings...)
	if len(devices) > 32 {
		result.Passive += " 本轮仅体检前 32 台录像机。"
		devices = devices[:32]
	}
	progress("读取录像机码流与硬盘")
	inspect, cancel := context.WithTimeout(ctx, 10*time.Second)
	rows := make([]Recorder, len(devices))
	queue := make(chan int, len(devices))
	for i := range devices {
		queue <- i
	}
	close(queue)
	for range min(8, len(devices)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				d := devices[i]
				if inspect.Err() != nil {
					rows[i] = Recorder{IP: d.IP, Vendor: d.Vendor, Error: "体检超时"}
					continue
				}
				rows[i] = w.Inspect(inspect, d, q.User, q.Password)
			}
		}()
	}
	wg.Wait()
	cancel()
	result.Recorders = rows
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	for _, nvr := range rows {
		for _, stream := range nvr.Streams.Streams {
			ip, err := netip.ParseAddr(stream.IP)
			if err == nil && !w.Scope.Contains(ip) && PrivateIP(stream.IP) && !slices.ContainsFunc(targets, func(t Target) bool { return t.IP == stream.IP }) && len(targets) < 24 {
				targets = append(targets, Target{IP: stream.IP, Group: Core})
			}
		}
	}
	// Keep representative targets in each group, including the routed comparison.
	reps := []Target{}
	for _, name := range []string{Access, Platform, Core} {
		n := 0
		for _, t := range targets {
			if t.Group == name && n < 3 {
				reps = append(reps, t)
				n++
			}
		}
	}
	progress("分段 Ping 对照")
	var frames []Frame
	if len(reps) > 0 {
		frames = sample(ctx, reps, w.Echo)
	}
	result.Segment = Analyze(reps, frames)
	makeVerdict(&result)
	return result, ctx.Err()
}

func makeVerdict(r *Result) {
	r.Verdict, r.Tone = "整体正常", "good"
	failure, overload := false, false
	for _, v := range r.Recorders {
		if v.Error != "" {
			failure = true
			r.Actions = append(r.Actions, fmt.Sprintf("核对 %s 的体检权限和链路：%s", v.IP, v.Error))
			continue
		}
		r.Checked++
		r.Online += v.Online
		r.Offline += v.Offline
		r.DisksBad += v.DisksBad
		r.LiveMbps += v.Streams.LiveMbps
		r.ConfigMbps += v.Streams.ConfigMbps
		r.HighStreams += len(v.Streams.High)
		if v.DisksBad > 0 || v.Offline > 0 {
			failure = true
			r.Actions = append(r.Actions, fmt.Sprintf("先查 %s 的 %d 块异常硬盘和 %d 路离线通道。", v.IP, v.DisksBad, v.Offline))
		}
	}
	if r.Segment.Bad {
		r.Actions = append(r.Actions, r.Segment.Verdict)
	}
	for _, v := range r.Recorders {
		if v.Error != "" {
			continue
		}
		if v.Streams.LiveMbps > 450 || v.Streams.ConfigMbps > 450 {
			overload = true
			r.Actions = append(r.Actions, fmt.Sprintf("核对 %s 接入码流，已上报码率合计接近千兆口的现场安全线。", v.IP))
		}
		if len(v.Streams.High) > 0 {
			ids := []string{}
			for _, s := range v.Streams.High {
				ids = append(ids, s.ID)
			}
			r.Actions = append(r.Actions, fmt.Sprintf("复核 %s 通道 %s，按画质要求考虑 H.265 和 2–4 Mbps；按 4 Mbps 上限估计可减少 %.1f Mbps。", v.IP, strings.Join(ids, "、"), v.Streams.SavingsMbps))
		}
	}
	switch {
	case len(r.Findings) > 0 || failure:
		r.Verdict, r.Tone = "二层冲突或 NVR 需核查", "bad"
		r.Actions = append(append([]string{}, r.Findings...), r.Actions...)
	case r.Segment.Bad:
		r.Verdict, r.Tone = "跨层链路拥堵或丢包", "bad"
	case overload || r.HighStreams > 0:
		r.Verdict, r.Tone = "码流偏高建议瘦身", "warn"
	case r.Checked == 0 || r.Segment.Rounds < 30 || r.Segment.Groups[0].Replies == 0 || r.Segment.Groups[1].Replies == 0 || r.Segment.Groups[2].Replies == 0:
		r.Verdict, r.Tone = "现场证据不足", "warn"
		r.Actions = append(r.Actions, "补齐已知 NVR、平台和跨网段目标，用相同网卡重新对照。")
	}
}

type Status struct {
	Running   bool    `json:"running"`
	StartedAt int64   `json:"startedAt"`
	Stage     string  `json:"stage"`
	Mode      string  `json:"mode"`
	Report    *Result `json:"report,omitempty"`
	Error     string  `json:"error,omitempty"`
}

type Manager struct {
	mu     sync.Mutex
	state  Status
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func (m *Manager) Start(q Input, w Work) error {
	if err := q.validate(w); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.state.Running {
		return errors.New("整网诊断正在运行或工作台已关闭")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 33*time.Second)
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	mode := "network"
	if len(q.Targets) > 0 {
		mode = "segment"
	}
	m.state = Status{Running: true, StartedAt: time.Now().UnixMilli(), Mode: mode, Stage: "准备中"}
	go func() {
		defer cancel()
		defer close(done)
		r, e := pipeline(ctx, q, w, func(stage string) { m.mu.Lock(); m.state.Stage = stage; m.mu.Unlock() })
		m.mu.Lock()
		defer m.mu.Unlock()
		m.state.Running = false
		m.state.Stage = "完成"
		if e != nil {
			m.state.Error = "诊断未完整结束：" + e.Error()
		}
		m.state.Report = &r
	}()
	return nil
}

func (m *Manager) Status() Status { m.mu.Lock(); defer m.mu.Unlock(); return m.state }
func (m *Manager) Stop()          { m.stop(false) }
func (m *Manager) Close()         { m.stop(true) }
func (m *Manager) stop(closeManager bool) {
	m.mu.Lock()
	if closeManager {
		m.closed = true
	}
	done, cancel := m.done, m.cancel
	m.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
