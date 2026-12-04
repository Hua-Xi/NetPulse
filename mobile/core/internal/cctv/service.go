package cctv

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"net/http"
	"netpulse.mobile/internal/cctvguard"
	"netpulse.mobile/internal/nvr"
	"netpulse.mobile/internal/nvrmetrics"
	"slices"
	"sort"
	"sync"
	"time"
)

type change struct {
	Device Device `json:"device"`
	Field  string `json:"field"`
	Value  string `json:"value"`
}
type diff struct {
	Target string `json:"target"`
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}
type edit struct {
	change
	Before string
}
type plan struct {
	replacement bool
	edits       []edit
	expires     time.Time
	timer       *time.Timer
}
type Service struct {
	mu         sync.Mutex
	plans      map[string]*plan
	allowLocal bool
}

func New() *Service { return &Service{plans: map[string]*plan{}} }
func (c *camera) enter(ctx context.Context) (func(), error) {
	return cctvguard.Acquire(ctx, c.origin.Hostname())
}
func (s *Service) Handle(r *http.Request, path string) (any, error) {
	if r.Method != "POST" {
		return nil, errors.New("此操作需要 POST")
	}
	var req struct {
		Devices     []Device `json:"devices"`
		Device      Device   `json:"device"`
		Action      string   `json:"action"`
		Confirmed   bool     `json:"confirmed"`
		ID          string   `json:"id"`
		Replacement bool     `json:"replacement"`
		Changes     []change `json:"changes"`
	}
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if e := decoder.Decode(&req); e != nil {
		return nil, errors.New("监控请求格式错误")
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("仅接受一份监控请求")
	}
	ctx := r.Context()
	switch path {
	case "reboot":
		if !req.Confirmed || len(req.Devices) == 0 || len(req.Devices) > 9 {
			return nil, errors.New("请选择 1–9 台设备并确认重启")
		}
		return s.reboot(ctx, req.Devices)
	case "preview":
		return s.preview(ctx, req.Changes, req.Replacement)
	case "apply":
		if !req.Confirmed {
			return nil, errors.New("请先确认预览差异")
		}
		return s.apply(ctx, req.ID)
	}
	c, e := req.Device.open(s.allowLocal)
	if e != nil {
		return nil, e
	}
	if path == "unlock" {
		if !req.Confirmed {
			return nil, errors.New("请先确认已核对设备账户")
		}
		cctvguard.Unlock(c.origin.Hostname())
		return map[string]bool{"ok": true}, nil
	}
	done, e := c.enter(ctx)
	if e != nil {
		return nil, e
	}
	defer done()
	switch path {
	case "recovery-qr":
		return c.recoveryQR(ctx)
	case "snapshot":
		b, e := c.snapshot(ctx)
		if e != nil {
			return nil, e
		}
		info, e := jpeg.DecodeConfig(bytes.NewReader(b))
		if e != nil || info.Width > 8192 || info.Height > 8192 || int64(info.Width)*int64(info.Height) > 32<<20 {
			return nil, errors.New("设备未返回支持的 JPEG 抓图")
		}
		return map[string]string{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)}, nil
	case "nvr":
		return c.inventory(ctx)
	case "config":
		values := make(map[string]string, 2)
		for _, field := range []string{"name", "osd"} {
			entry, err := c.config(ctx, field)
			if err != nil {
				return nil, err
			}
			values[field] = entry.before
		}
		return values, nil
	case "lens":
		if req.Action == "flip" && !req.Confirmed {
			return nil, errors.New("请先确认画面翻转")
		}
		if e = c.lens(ctx, req.Action); e != nil {
			return nil, e
		}
		return map[string]bool{"ok": true}, nil
	default:
		return nil, errors.New("未知监控操作")
	}
}
func (s *Service) Inventory(ctx context.Context, d Device) (nvr.Report, error) {
	c, err := d.open(s.allowLocal)
	if err != nil {
		return nvr.Report{}, err
	}
	release, err := c.enter(ctx)
	if err != nil {
		return nvr.Report{}, err
	}
	defer release()
	return c.inventory(ctx)
}
func (c *camera) inventory(ctx context.Context) (nvr.Report, error) {
	report := nvr.Report{Channels: []nvr.Item{}, Disks: []nvr.Item{}}
	if c.Vendor == "onvif" {
		d, e := c.services(ctx)
		if e != nil {
			return report, e
		}
		report.Warnings = []string{"ONVIF 只提供视频通道，硬盘状态请用录像机厂商协议读取。"}
		for i, p := range d.Profiles {
			report.Channels = append(report.Channels, nvr.Item{ID: fmt.Sprint(i + 1), Name: p.Name, Status: "未知"})
		}
		return report, nil
	}
	var authChallenge string
	c.nvrChallenge = &authChallenge
	defer func() { c.nvrChallenge = nil }()
	ch, hd := "/ISAPI/ContentMgmt/InputProxy/channels/status", "/ISAPI/ContentMgmt/Storage/hdd"
	parse := nvr.Hik
	if c.Vendor == "dahua" {
		ch, hd = "/cgi-bin/configManager.cgi?action=getConfig&name=ChannelTitle", "/cgi-bin/storageDevice.cgi?action=getDeviceAllInfo"
		parse = nvr.Dahua
	}
	b, e := c.request(ctx, "GET", ch, "", nil, 2<<20)
	if e != nil {
		return report, e
	}
	channelData := b
	report.Channels, e = parse(b, false)
	if e != nil {
		return report, e
	}
	b, e = c.request(ctx, "GET", hd, "", nil, 2<<20)
	if e != nil {
		return report, e
	}
	report.Disks, e = parse(b, true)
	if e != nil {
		return report, e
	}
	// Older recorders can supply only channel labels. Keep the status unknown
	// when the optional state API is absent, still enforcing lockouts on it.
	if c.Vendor == "dahua" {
		b, e = c.request(ctx, "GET", "/cgi-bin/LogicDeviceManager.cgi?action=getCameraState&channel=All", "", nil, 1<<20)
		if e != nil {
			var code httpFailure
			if errors.Is(e, errUnsupported) || (errors.As(e, &code) && (code == 400 || code == 404 || code == 405 || code == 501)) {
				report.Warnings = []string{"此录像机未提供实时通道状态。"}
			} else {
				return report, e
			}
		} else {
			nvr.DahuaStates(report.Channels, b)
		}
	}
	metrics, notes, err := nvrmetrics.Inspect(ctx, c.Vendor, func(ctx context.Context, path string) ([]byte, error) {
		return c.request(ctx, "GET", path, "", nil, 2<<20)
	}, func(err error) bool {
		var code httpFailure
		return errors.Is(err, errCameraAuthRejected) || (errors.As(err, &code) && code == 403)
	}, channelData)
	report.StreamSummary = metrics
	report.Warnings = append(report.Warnings, notes...)
	return report, err
}
func (s *Service) preview(ctx context.Context, changes []change, replacement bool) (any, error) {
	if len(changes) == 0 || len(changes) > 32 {
		return nil, errors.New("每次可预览 1 至 32 项变更")
	}
	p := &plan{replacement: replacement}
	out := []diff{}
	seen := map[string]bool{}
	ips := map[string]bool{}
	selected := map[string]bool{}
	for _, ch := range changes {
		c, e := ch.Device.open(s.allowLocal)
		if e != nil {
			return nil, e
		}
		selected[c.origin.Hostname()] = true
	}
	for _, ch := range changes {
		c, e := ch.Device.open(s.allowLocal)
		if e != nil {
			return nil, e
		}
		if e = validateValue(ch.Field, ch.Value); e != nil {
			return nil, e
		}
		key := c.origin.Hostname() + "/" + ch.Field
		if ch.Field == "osd" {
			key += fmt.Sprint(c.Channel)
		}
		if addressEdit(ch.Field) {
			key = c.origin.Hostname() + "/network"
		}
		if seen[key] {
			return nil, errors.New("同一设备的配置项重复")
		}
		seen[key] = true
		if ch.Field == "ip" {
			if selected[ch.Value] && ch.Value != c.origin.Hostname() {
				return nil, errors.New("新地址已由本次选择的另一台设备使用")
			}
			if ips[ch.Value] {
				return nil, errors.New("多个设备不可使用相同的新地址")
			}
			ips[ch.Value] = true
		}
		done, e := c.enter(ctx)
		if e != nil {
			return nil, e
		}
		ent, e := c.config(ctx, ch.Field)
		done()
		if e != nil {
			return nil, e
		}
		if ent.before == ch.Value {
			continue
		}
		p.edits = append(p.edits, edit{ch, ent.before})
		out = append(out, diff{c.origin.Host, ch.Field, ent.before, ch.Value})
	}
	if len(out) == 0 {
		return nil, errors.New("配置没有变化")
	}
	var random [16]byte
	if _, e := rand.Read(random[:]); e != nil {
		return nil, e
	}
	id := hex.EncodeToString(random[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.plans) >= 64 {
		return nil, errors.New("待确认预览过多，请稍后重试")
	}
	p.expires = time.Now().Add(90 * time.Second)
	s.plans[id] = p
	p.timer = time.AfterFunc(time.Until(p.expires), func() { s.mu.Lock(); delete(s.plans, id); s.mu.Unlock() })
	return map[string]any{"id": id, "expires": p.expires.UTC().Format(time.RFC3339), "changes": out}, nil
}

type result struct {
	Target string `json:"target"`
	Field  string `json:"field"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

func (s *Service) apply(ctx context.Context, id string) (any, error) {
	s.mu.Lock()
	p := s.plans[id]
	delete(s.plans, id)
	if p != nil {
		p.timer.Stop()
	}
	s.mu.Unlock()
	if p == nil || time.Now().After(p.expires) {
		return nil, errors.New("预览已过期或已执行，请重新读取配置")
	}
	sort.SliceStable(p.edits, func(i, j int) bool { return !addressEdit(p.edits[i].Field) && addressEdit(p.edits[j].Field) })
	results := []result{}
	for _, op := range p.edits {
		c, e := op.Device.open(s.allowLocal)
		if e != nil {
			return nil, e
		}
		r := result{Target: c.origin.Host, Field: op.Field}
		if p.replacement && op.Field == "ip" && slices.ContainsFunc(results, func(prior result) bool {
			return prior.Target == r.Target && !prior.OK
		}) {
			r.Error = "前面的模板写入失败，保留新机的临时 IP"
			results = append(results, r)
			continue
		}
		done, e := c.enter(ctx)
		if e == nil {
			ent, err := c.config(ctx, op.Field)
			e = err
			if e == nil && ent.before != op.Before {
				e = errors.New("设备配置已变化，请重新预览")
			}
			if e == nil {
				e = ent.write(ctx, op.Value)
			}
			done()
		}
		r.OK = e == nil
		if e != nil {
			r.Error = e.Error()
		}
		results = append(results, r)
	}
	return map[string]any{"results": results}, nil
}
