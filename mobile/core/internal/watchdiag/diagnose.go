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
	DisableSample bool        `json:"disableSample"`
	SampleIP      string      `json:"sampleIP"`
	SampleChannel string      `json:"sampleChannel"`
	Cross         bool        `json:"cross"`
	ExtraScope    string      `json:"extraScope"`
	SNMPCommunity string      `json:"snmpCommunity"`
	Adapter       int         `json:"adapter"`
	Source        string      `json:"source"`
	Critical      string      `json:"critical"`
	Remember      bool        `json:"remember"`
	Targets       []Target    `json:"targets"`
	Recorders     []Selection `json:"recorders"`
}

type Selection struct {
	IP         string `json:"ip"`
	Vendor     string `json:"vendor"`
	User       string `json:"user"`
	Password   string `json:"password"`
	Discovered bool   `json:"discovered"`
}

type Device struct {
	Open       []int  `json:"-"`
	Cross      bool   `json:"cross,omitempty"`
	Unverified bool   `json:"unverified,omitempty"`
	IP         string `json:"ip"`
	Vendor     string `json:"vendor"`
	Kind       string `json:"kind"`
	Model      string `json:"model"`
	Serial     string `json:"serial"`
	MAC        string `json:"mac"`
	Saved      bool   `json:"saved"`
	URL        string `json:"-"`
	Conflict   bool   `json:"-"`
}

type Survey struct {
	Candidates []string `json:"candidates,omitempty"`
	Notes      []string `json:"notes,omitempty"`
	Recorders  []Device `json:"recorders"`
	Findings   []string `json:"findings"`
}

type surveySnapshot struct {
	Survey
	adapter      int
	site         string
	scope        netip.Prefix
	expires      time.Time
	observations []ObservedDevice
	blocked      map[string]bool
	decoder      string
}

type selectedRecorder struct {
	device         Device
	user, password string
	save           bool
}
type ObservedDevice struct {
	Open     []int  `json:"-"`
	Conflict bool   `json:"-"`
	IP       string `json:"ip"`
	Kind     string `json:"kind"`
	Model    string `json:"model"`
	MAC      string `json:"mac"`
	Vendor   string `json:"vendor"`
	Serial   string `json:"serial"`
}
type Recorder struct {
	SampleNotice   string             `json:"sampleNotice,omitempty"`
	OnlineChannels []string           `json:"-"`
	IP             string             `json:"ip"`
	Vendor         string             `json:"vendor"`
	Online         int                `json:"online"`
	Offline        int                `json:"offline"`
	DisksBad       int                `json:"disksBad"`
	Streams        nvrmetrics.Summary `json:"streams"`
	Error          string             `json:"error,omitempty"`
	Notice         string             `json:"notice,omitempty"`
}

type Result struct {
	Reconciliation *Reconciliation  `json:"reconciliation,omitempty"`
	Observations   []ObservedDevice `json:"observations,omitempty"`
	Verdict        string           `json:"verdict"`
	Tone           string           `json:"tone"`
	Devices        int              `json:"devices"`
	Checked        int              `json:"checked"`
	Online         int              `json:"online"`
	Offline        int              `json:"offline"`
	DisksBad       int              `json:"disksBad"`
	LiveMbps       float64          `json:"liveMbps"`
	ConfigMbps     float64          `json:"configMbps"`
	HighStreams    int              `json:"highStreams"`
	Recorders      []Recorder       `json:"recorders"`
	Segment        Segment          `json:"segment"`
	Passive        string           `json:"passive"`
	Findings       []string         `json:"findings"`
	Actions        []string         `json:"actions"`
}

type Work struct {
	Sample   SampleFunc
	Site     string
	History  func(context.Context) []Sight
	Scope    netip.Prefix
	Gateway  string
	Discover func(context.Context) ([]Device, error)
	Extend   func(context.Context, Input) (CrossResult, error)
	Passive  func(context.Context) ([]string, error)
	Inspect  func(context.Context, Device, string, string) Recorder
	Load     func(Device) (string, string, error)
	Save     func(Device, string, string) error
	Echo     Echo
}

func (q Input) validate(work Work) error {
	if !work.Scope.IsValid() || !PrivateIP(work.Scope.Addr().String()) || work.Echo == nil {
		return errors.New("请选择有局域网 IPv4 的现场网卡")
	}
	if len(q.Targets) > 0 {
		if len(q.Recorders) > 0 {
			return errors.New("录像机体检和独立分段采样请分别运行")
		}
		return validTargets(q.Targets)
	}
	if work.Inspect == nil || len(q.Recorders) == 0 || len(q.Recorders) > 32 {
		return errors.New("请勾选 1 至 32 台录像机参加本轮体检")
	}
	if q.Critical != "" && !PrivateIP(q.Critical) {
		return errors.New("关键业务 IP 须为局域网 IPv4")
	}
	return nil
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

func summarizeSurvey(scope netip.Prefix, found []Device) surveySnapshot {
	survey := surveySnapshot{
		Survey:  Survey{Recorders: []Device{}, Findings: []string{}},
		blocked: make(map[string]bool),
	}
	chosen := map[string]Device{}
	seen := map[string]bool{}
	for _, d := range found {
		if !PrivateIP(d.IP) || d.IP == scope.Addr().String() {
			continue
		}
		survey.observations = append(survey.observations, ObservedDevice{IP: d.IP, Kind: d.Kind, Model: d.Model, MAC: d.MAC, Vendor: d.Vendor, Serial: d.Serial, Open: d.Open, Conflict: d.Conflict})
		if seen[d.IP] || d.Conflict {
			survey.blocked[d.IP] = true
		}
		seen[d.IP] = true
		ip, _ := netip.ParseAddr(d.IP)
		if !scope.Contains(ip) && !d.Cross {
			continue
		}
		if strings.Contains(d.Kind, "解码") && survey.decoder == "" {
			survey.decoder = d.IP
		}
		if !strings.Contains(d.Kind, "录像") && !strings.Contains(strings.ToUpper(d.Kind), "NVR") {
			continue
		}
		d.Vendor = cameraVendor(d.Vendor)
		if d.Vendor != "" {
			chosen[d.IP] = d
		}
	}
	if len(survey.blocked) > 0 {
		survey.Findings = append(survey.Findings, "发现同一地址有多条设备身份，已跳过该地址的凭据请求。")
	}
	for i := range survey.observations {
		survey.observations[i].Conflict = survey.blocked[survey.observations[i].IP]
	}
	for ip, d := range chosen {
		if !survey.blocked[ip] {
			survey.Recorders = append(survey.Recorders, d)
		}
	}
	sort.Slice(survey.Recorders, func(i, j int) bool { return survey.Recorders[i].IP < survey.Recorders[j].IP })
	return survey
}

func (m *Manager) Discover(ctx context.Context, q Input, w Work) (Survey, error) {
	if w.Discover == nil || !w.Scope.IsValid() {
		return Survey{}, errors.New("请选择现场网卡")
	}
	var cross CrossResult
	var crossErr error
	var wg sync.WaitGroup
	if q.Cross && w.Extend != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			phase, cancel := context.WithTimeout(ctx, 37*time.Second)
			defer cancel()
			cross, crossErr = w.Extend(phase, q)
		}()
	}
	phase, cancel := context.WithTimeout(ctx, 5500*time.Millisecond)
	found, err := w.Discover(phase)
	cancel()
	wg.Wait()
	if crossErr != nil {
		return Survey{}, crossErr
	}
	if err != nil {
		return Survey{}, err
	}
	if ctx.Err() != nil {
		return Survey{}, ctx.Err()
	}
	snapshot := summarizeSurvey(w.Scope, append(found, cross.Devices...))
	snapshot.Candidates, snapshot.Notes = cross.Candidates, cross.Notes
	snapshot.scope, snapshot.adapter, snapshot.expires, snapshot.site = w.Scope, q.Adapter, time.Now().Add(10*time.Minute), w.Site
	m.mu.Lock()
	m.survey = snapshot
	m.mu.Unlock()
	return Survey{Recorders: slices.Clone(snapshot.Recorders), Findings: slices.Clone(snapshot.Findings), Candidates: slices.Clone(snapshot.Candidates), Notes: slices.Clone(snapshot.Notes)}, nil
}

func (survey surveySnapshot) resolve(q Input, w Work) ([]selectedRecorder, error) {
	rows := make([]selectedRecorder, 0, len(q.Recorders))
	seen := make(map[string]bool)
	for _, sel := range q.Recorders {
		vendor := cameraVendor(sel.Vendor)
		if !PrivateIP(sel.IP) || sel.IP == w.Scope.Addr().String() || vendor == "" {
			return nil, errors.New("请填写录像机的局域网 IPv4 并选择海康或大华")
		}
		if survey.blocked[sel.IP] || seen[sel.IP] {
			return nil, fmt.Errorf("%s 的地址重复或存在 IP 冲突，请核对后再试", sel.IP)
		}
		seen[sel.IP] = true
		d := Device{IP: sel.IP, Vendor: vendor, Kind: "录像机"}
		index := slices.IndexFunc(survey.Recorders, func(candidate Device) bool { return candidate.IP == sel.IP })
		if index >= 0 {
			d = survey.Recorders[index]
			if d.Vendor != vendor {
				return nil, fmt.Errorf("%s 的品牌与本轮发现结果不同，请核对", sel.IP)
			}
		} else if sel.Discovered {
			return nil, fmt.Errorf("%s 的发现记录已失效，请重新扫描或手动添加", sel.IP)
		}
		user, password := strings.TrimSpace(sel.User), sel.Password
		save := q.Remember && password != ""
		if password == "" && w.Load != nil {
			var err error
			user, password, err = w.Load(d)
			if err != nil {
				return nil, fmt.Errorf("%s 的本机凭据无法读取，请重新填写", d.IP)
			}
		}
		if strings.TrimSpace(user) == "" || len(user) > 128 || password == "" || len(password) > 512 {
			return nil, fmt.Errorf("请填写 %s 的已知账号和密码", sel.IP)
		}
		rows = append(rows, selectedRecorder{d, user, password, save})
	}
	return rows, nil
}

func pingTargets(scope netip.Prefix, devices []selectedRecorder, critical, gateway string) []Target {
	targets := []Target{}
	add := func(ip, group string) {
		if !PrivateIP(ip) || ip == scope.Addr().String() || slices.ContainsFunc(targets, func(t Target) bool { return t.IP == ip }) {
			return
		}
		targets = append(targets, Target{IP: ip, Group: group})
	}
	add(critical, Platform)
	add(gateway, Platform)
	for _, row := range devices {
		ip, _ := netip.ParseAddr(row.device.IP)
		group := Core
		if scope.Contains(ip) {
			group = Access
		}
		add(row.device.IP, group)
	}
	return targets
}

func pipeline(ctx context.Context, q Input, w Work, survey surveySnapshot, devices []selectedRecorder, progress func(string)) (Result, error) {
	var result Result
	if len(q.Targets) > 0 {
		progress("分段 Ping 采样")
		result.Segment = Analyze(q.Targets, sample(ctx, q.Targets, w.Echo))
		return result, ctx.Err()
	}
	result.Observations = slices.Clone(survey.observations)
	result.Devices = len(result.Observations)
	result.Findings = slices.Clone(survey.Findings)
	for _, row := range devices {
		d := row.device
		if !slices.ContainsFunc(result.Observations, func(observed ObservedDevice) bool { return observed.IP == d.IP }) {
			result.Observations = append(result.Observations, ObservedDevice{IP: d.IP, Kind: d.Kind, Model: d.Model, MAC: d.MAC, Vendor: d.Vendor, Serial: d.Serial, Open: d.Open, Conflict: d.Conflict})
		}
	}
	if q.Critical == "" {
		q.Critical = survey.decoder
	}
	targets := pingTargets(w.Scope, devices, q.Critical, w.Gateway)
	var wg sync.WaitGroup
	var passiveFindings []string
	result.Passive = "本机未开启被动抓包能力，已跳过二层静听。"
	passive := result.Passive
	if w.Passive != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			phase, cancel := context.WithTimeout(ctx, 5200*time.Millisecond)
			defer cancel()
			findings, err := w.Passive(phase)
			if err == nil {
				passiveFindings = findings
				passive = "已在当前网卡静听 5 秒。"
			} else {
				passive = "二层静听未完成。"
			}
		}()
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
				row := devices[i]
				d := row.device
				if inspect.Err() != nil {
					rows[i] = Recorder{IP: d.IP, Vendor: d.Vendor, Error: "体检超时"}
					continue
				}
				rows[i] = w.Inspect(inspect, d, row.user, row.password)
				if rows[i].Error == "" && row.save && w.Save != nil && inspect.Err() == nil {
					if err := w.Save(d, row.user, row.password); err != nil {
						rows[i].Notice = "体检完成，未能加密保存本机凭据"
					}
				}
			}
		}()
	}
	wg.Wait()
	cancel()
	if !q.DisableSample && w.Sample != nil {
		progress("RTSP 短时取样")
		automaticSamples(ctx, rows, devices, w.Sample)
	}
	result.Recorders = rows
	result.Passive = passive
	result.Findings = append(result.Findings, passiveFindings...)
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
	var history []Sight
	if w.History != nil && survey.scope.IsValid() {
		history = w.History(ctx)
	}
	audit := reconcile(w.Scope, result.Observations, rows, history)
	result.Reconciliation = &audit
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
	failure, overload, depthWarning := false, false, false
	for _, v := range r.Recorders {
		if v.Error != "" {
			failure = true
			r.Actions = append(r.Actions, fmt.Sprintf("核对 %s 的体检权限和链路：%s", v.IP, v.Error))
			continue
		}
		if depth := v.Streams.Depth; depth != nil {
			if depth.ClockTone == "bad" {
				failure = true
				r.Actions = append(r.Actions, v.IP+" "+depth.Clock+"，影响回放取证与国标注册，请校时。")
			} else if depth.ClockTone == "warn" {
				depthWarning = true
				r.Actions = append(r.Actions, v.IP+" "+depth.Clock+"，建议核对 NTP。")
			}
			for _, id := range depth.Disabled {
				if slices.Contains(v.OnlineChannels, id) {
					depthWarning = true
					r.Actions = append(r.Actions, v.IP+" 在线通道 "+id+" 未启用本地录像，若采用中心存储 CVR 请以平台存储计划为准。")
				}
			}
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
			var issues []string
			if v.DisksBad > 0 {
				issues = append(issues, fmt.Sprintf("%d 块异常硬盘", v.DisksBad))
			}
			if v.Offline > 0 {
				issues = append(issues, fmt.Sprintf("%d 路离线通道", v.Offline))
			}
			r.Actions = append(r.Actions, fmt.Sprintf("先查 %s 的 %s。", v.IP, strings.Join(issues, "和")))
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
	case depthWarning:
		r.Verdict, r.Tone = "时钟或录像计划需核对", "warn"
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
	network, segment reportRun
	audit            PlatformAudit
	mu               sync.Mutex
	state            Status
	cancel           context.CancelFunc
	done             chan struct{}
	closed           bool
	survey           surveySnapshot
	lastScope        netip.Prefix
	lastSite         string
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
	survey := m.survey
	if survey.scope != w.Scope || survey.adapter != q.Adapter || survey.site != w.Site || time.Now().After(survey.expires) {
		survey = surveySnapshot{}
	}
	devices, err := survey.resolve(q, w)
	if err != nil {
		return err
	}
	var existing *Result
	index := -1
	if q.SampleIP != "" {
		existing = m.state.Report
		if len(devices) != 1 || devices[0].device.IP != q.SampleIP || w.Sample == nil || existing == nil || m.state.Mode != "network" ||
			m.lastScope != w.Scope || m.lastSite != w.Site {
			return errors.New("请先完成该录像机的体检，再选择要实测的通道")
		}
		index = slices.IndexFunc(existing.Recorders, func(r Recorder) bool { return r.IP == q.SampleIP && r.Vendor == devices[0].device.Vendor })
		if index < 0 || q.SampleChannel == "" || len(samplingPlan(existing.Recorders[index], q.SampleChannel)) == 0 {
			return errors.New("该录像机没有可用的所选通道")
		}
	}
	q.Recorders = nil
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	done := make(chan struct{})
	m.cancel, m.done = cancel, done
	mode := "network"
	if len(q.Targets) > 0 {
		mode = "segment"
	}
	m.state = Status{Running: true, StartedAt: time.Now().UnixMilli(), Mode: mode, Stage: "准备中", Report: existing}
	go func() {
		defer cancel()
		defer close(done)
		progress := func(stage string) { m.mu.Lock(); m.state.Stage = stage; m.mu.Unlock() }
		var r Result
		var e error
		if index >= 0 {
			progress("RTSP 手动取样")
			r = *existing
			r.Recorders = slices.Clone(r.Recorders)
			r.Recorders[index].SampleNotice = ""
			phase, cancel := context.WithTimeout(ctx, 22*time.Second)
			collectSamples(phase, &r.Recorders[index], devices[0], q.SampleChannel, w.Sample)
			cancel()
			e = ctx.Err()
		} else {
			r, e = pipeline(ctx, q, w, survey, devices, progress)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.state.Running = false
		m.state.Stage = "完成"
		if e != nil {
			m.state.Error = "诊断未完整结束：" + e.Error()
		}
		m.state.Report = &r
		m.lastScope, m.lastSite = w.Scope, w.Site
		run := reportRun{w.Site, w.Scope.Addr().String(), w.Scope.Masked().String(), m.state.StartedAt, &r}
		if mode == "segment" {
			m.segment = run
		} else {
			m.network = run
			if index < 0 {
				m.audit = PlatformAudit{}
			}
		}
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
