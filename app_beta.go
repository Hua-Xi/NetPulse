package main

import (
	"context"
	"net/url"
	"netpulse/internal/cctv"
	"netpulse/internal/cctvprov"
	"netpulse/internal/handover"
	"netpulse/internal/perf"
	"netpulse/internal/traffic"
	"strings"
	"sync"
)

type ServerStatus struct {
	Active  bool         `json:"active"`
	Report  *perf.Report `json:"report,omitempty"`
	Message string       `json:"message"`
}
type serverView struct {
	mu     sync.Mutex
	status ServerStatus
}

func (a *App) PerfStatus() ServerStatus {
	a.perfView.mu.Lock()
	defer a.perfView.mu.Unlock()
	return a.perfView.status
}
func (a *App) StartPerfServer(listen string) (perf.Ticket, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "perf-server")
	if e != nil {
		return perf.Ticket{}, e
	}
	s, e := perf.Listen(listen)
	if e != nil {
		end()
		return perf.Ticket{}, e
	}
	a.perfView.mu.Lock()
	a.perfView.status = ServerStatus{Active: true}
	a.perfView.mu.Unlock()
	go func() {
		defer end()
		r, e := s.Serve(ctx)
		a.perfView.mu.Lock()
		defer a.perfView.mu.Unlock()
		v := ServerStatus{}
		if e != nil {
			v.Message = "监听已结束或对端已断开"
		} else {
			v.Report = &r
		}
		a.perfView.status = v
	}()
	return s.Ticket(), nil
}
func (a *App) RunPerf(cfg perf.Config, token string) (perf.Report, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "perf")
	if e != nil {
		return perf.Report{}, e
	}
	defer end()
	return perf.Test(ctx, cfg, token)
}
func (a *App) ReadTraffic(seconds, index int) (traffic.Report, error) {
	return a.readTraffic(a.ctx, seconds, index)
}
func (a *App) readTraffic(ctx context.Context, seconds, index int) (traffic.Report, error) {
	ctx, end, e := a.fieldJobs.begin(ctx, "traffic")
	if e != nil {
		return traffic.Report{}, e
	}
	defer end()
	return traffic.Run(ctx, seconds, index)
}
func (a *App) AuditCameras(request cctv.Request) ([]cctv.Result, error) {
	return a.auditCameras(a.ctx, request)
}
func (a *App) auditCameras(ctx context.Context, req cctv.Request) ([]cctv.Result, error) {
	ctx, end, e := a.fieldJobs.begin(ctx, "cctv")
	if e != nil {
		return nil, e
	}
	defer end()
	req.CameraMACs = make(map[string]string)
	for _, target := range req.Targets {
		u, parseErr := url.Parse(strings.TrimSpace(target))
		if parseErr == nil && u != nil {
			ip := u.Hostname()
			req.CameraMACs[ip] = a.cameraDevice(cctvprov.Device{IP: ip}).MAC
		}
	}
	r, err := cctv.Audit(ctx, a.store, req)
	if err == nil {
		err = handover.SaveCameras(ctx, a.store, r)
	}
	return r, err
}
func (a *App) CameraRules() []cctv.Rule { return cctv.Rules() }
