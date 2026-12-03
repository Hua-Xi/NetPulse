package main

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"netpulse/internal/handover"
	"netpulse/internal/l2radar"
	"netpulse/internal/ping"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"strings"
	"sync"
	"time"
)

type auditJob struct {
	cancel    context.CancelFunc
	startedAt int64
	target    string
}
type auditJobs struct {
	mu     sync.Mutex
	jobs   map[string]auditJob
	closed bool
	wg     sync.WaitGroup
}

func (j *auditJobs) begin(ctx context.Context, k string, target ...string) (context.Context, func(), error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed || j.jobs[k].cancel != nil {
		return nil, nil, errors.New("同类体检正在运行或窗口正在关闭")
	}
	if j.jobs == nil {
		j.jobs = map[string]auditJob{}
	}
	ctx, cancel := context.WithCancel(ctx)
	job := auditJob{cancel: cancel, startedAt: time.Now().UnixMilli()}
	if len(target) > 0 {
		job.target = target[0]
	}
	j.jobs[k] = job
	j.wg.Add(1)
	return ctx, func() { j.mu.Lock(); defer j.mu.Unlock(); cancel(); delete(j.jobs, k); j.wg.Done() }, nil
}
func (j *auditJobs) close() {
	j.mu.Lock()
	j.closed = true
	for _, job := range j.jobs {
		job.cancel()
	}
	j.mu.Unlock()
	j.wg.Wait()
}
func (a *App) StopFieldAudit(kind string) {
	j := &a.fieldJobs
	j.mu.Lock()
	defer j.mu.Unlock()
	if c := j.jobs[kind].cancel; c != nil {
		c()
	}
}
func (a *App) runRadar(ctx context.Context, i, seconds int, dhcp bool) (l2radar.Report, error) {
	ctx, end, e := a.fieldJobs.begin(ctx, "radar")
	if e != nil {
		return l2radar.Report{}, e
	}
	defer end()
	return l2radar.Run(ctx, i, seconds, dhcp)
}
func (a *App) RunRadar(i, seconds int, dhcp bool) (l2radar.Report, error) {
	a.recipe.Note("radar")
	return a.runRadar(a.ctx, i, seconds, dhcp)
}
func (a *App) runSNMP(ctx context.Context, ip, community string) (snmpaudit.Report, error) {
	ctx, end, e := a.fieldJobs.begin(ctx, "snmp")
	if e != nil {
		return snmpaudit.Report{}, e
	}
	defer end()
	r, err := snmpaudit.Run(ctx, a.store, ip, community)
	if err == nil {
		err = handover.SaveSNMP(ctx, a.store, r)
	}
	if err == nil && len(r.Optics) > 0 {
		err = a.rememberCable(ctx, CableEvidence{Source: "SNMP 光模块", Device: r.Target, Optics: r.Optics})
	}
	return r, err
}
func (a *App) RunSNMP(ip, community string) (snmpaudit.Report, error) {
	a.recipe.Note("snmp")
	return a.runSNMP(a.ctx, ip, community)
}

type CableSample struct {
	Online   bool    `json:"online"`
	Millis   float64 `json:"ms"`
	Observed string  `json:"observed"`
}

func (a *App) CableEcho(ip string, interval int) (CableSample, error) {
	addr, e := netip.ParseAddr(strings.TrimSpace(ip))
	if e != nil || addr.IsMulticast() || addr.IsUnspecified() || addr.String() == "255.255.255.255" || interval < 250 || interval > 1000 {
		return CableSample{}, errors.New("请输入单个目标 IP，节拍范围 250–1000 毫秒")
	}
	ctx, end, e := a.fieldJobs.begin(a.ctx, "cable")
	if e != nil {
		return CableSample{}, e
	}
	defer end()
	v := ping.Probe(ctx, ping.Config{Target: addr.String(), Protocol: "icmp", Count: 1, Size: 32, TimeoutMS: interval, TTL: 64}, 1)
	if ctx.Err() != nil {
		return CableSample{}, ctx.Err()
	}
	if v.Status == "error" {
		return CableSample{}, errors.New(v.Error)
	}
	a.phone.mu.Lock()
	a.phone.data.Cable = "无响应"
	if v.Status == "success" {
		a.phone.data.Cable = fmt.Sprintf("在线 %.2f ms", v.RTTMs)
	}
	a.phone.mu.Unlock()
	return CableSample{v.Status == "success", v.RTTMs, time.Now().Format(time.RFC3339Nano)}, nil
}
func (a *App) SaveCableNote(ip, note string) error {
	return storage.SaveCableNote(a.ctx, a.store, ip, note)
}
