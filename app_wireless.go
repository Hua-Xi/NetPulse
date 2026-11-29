package main

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/firewall"
	"netpulse/internal/wifi"
)

type RoamView struct {
	Running bool             `json:"running"`
	Events  []wifi.RoamEvent `json:"events"`
	Note    string           `json:"note"`
}
type roamMonitor struct {
	sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	view   RoamView
	closed bool
}

func (a *App) WirelessScan() (wifi.Report, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "wifi-scan")
	if err != nil {
		return wifi.Report{}, err
	}
	defer end()
	ctx, stop := context.WithTimeout(ctx, 15*time.Second)
	defer stop()
	return wifi.Scan(ctx)
}
func (a *App) LocationSettings() error { return launchInstaller("ms-settings:privacy-location") }
func (a *App) StartRoaming(seconds int) error {
	if seconds < 1 || seconds > 30 {
		return errors.New("采样间隔请填 1 到 30 秒")
	}
	m := &a.roaming
	m.Lock()
	defer m.Unlock()
	if m.closed || m.cancel != nil {
		return errors.New("请先停止当前记录")
	}
	ctx, stop := context.WithCancel(a.ctx)
	m.cancel = stop
	m.done = make(chan struct{})
	m.view = RoamView{Running: true, Events: []wifi.RoamEvent{}}
	go func() {
		defer stop()
		err := wifi.Track(ctx, time.Duration(seconds)*time.Second, func(ev wifi.RoamEvent) {
			if ev.Kind == "roam" {
				runtime.EventsEmit(a.ctx, "field:voice", "roam")
			}
			m.Lock()
			defer m.Unlock()
			if len(m.view.Events) >= 300 {
				copy(m.view.Events, m.view.Events[1:])
				m.view.Events = m.view.Events[:299]
			}
			m.view.Events = append(m.view.Events, ev)
		})
		m.Lock()
		defer m.Unlock()
		if err != nil && !errors.Is(err, context.Canceled) {
			m.view.Note = err.Error()
		}
		m.view.Running = false
		m.cancel = nil
		close(m.done)
	}()
	return nil
}
func (a *App) RoamingView() RoamView {
	m := &a.roaming
	m.Lock()
	defer m.Unlock()
	v := m.view
	v.Events = append([]wifi.RoamEvent{}, v.Events...)
	return v
}
func (m *roamMonitor) stop(closing bool) {
	m.Lock()
	if closing {
		m.closed = true
	}
	stop, done := m.cancel, m.done
	if stop != nil {
		stop()
	}
	m.Unlock()
	if done != nil {
		<-done
	}
}
func (a *App) StopRoaming() { a.roaming.stop(false) }
func (a *App) FirewallStatus(protocol string, port int) (firewall.Report, error) {
	ctx, stop := context.WithTimeout(a.ctx, 20*time.Second)
	defer stop()
	return firewall.Check(ctx, protocol, port)
}
