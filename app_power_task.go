// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"syscall"
	"time"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/cctvwall"
)

type PowerTaskState struct {
	Active     bool   `json:"active"`
	IP         string `json:"ip"`
	Started    int64  `json:"started"`
	Response   string `json:"response"`
	Management string `json:"management"`
	Media      string `json:"media"`
	Status     string `json:"status"`
}
type cameraPower struct {
	mu    sync.Mutex
	state PowerTaskState
}

func (a *App) PowerTaskStatus() PowerTaskState {
	a.power.mu.Lock()
	defer a.power.mu.Unlock()
	return a.power.state
}
func (a *App) StartPowerTask(dev cctvprov.Device, login cameradesk.Login) error {
	u, e := dev.Endpoint()
	if e != nil {
		return e
	}
	ctx, end, e := a.fieldJobs.begin(a.ctx, "power")
	if e != nil {
		return e
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	credential, credErr := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), login)
	media := "等待视频首帧"
	if credErr != nil {
		media = "未测（缺少授权视频凭据）"
	}
	start := time.Now()
	a.power.mu.Lock()
	a.power.state = PowerTaskState{Active: true, IP: dev.IP, Started: start.UnixMilli(), Response: "等待应答", Management: "等待握手", Media: media, Status: "上电计时中"}
	a.power.mu.Unlock()
	go func() {
		defer end()
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		var wg sync.WaitGroup
		// A refusal proves the host answered, while a successful handshake also
		// establishes the first management-service milestone.
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				c, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(dev.IP, port))
				if c != nil {
					c.Close()
				}
				if err == nil || errors.Is(err, syscall.ECONNREFUSED) {
					elapsed := fmt.Sprintf("%.2f 秒", time.Since(start).Seconds())
					a.power.mu.Lock()
					if a.power.state.Response == "等待应答" {
						a.power.state.Response = elapsed
					}
					if err == nil {
						a.power.state.Management = elapsed + " · TCP/" + port
					}
					a.power.mu.Unlock()
					if err == nil {
						return
					}
				}
				if !nextPowerAttempt(ctx) {
					return
				}
			}
		}()
		if credErr == nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for ctx.Err() == nil {
					read, stop := context.WithTimeout(ctx, 5*time.Second)
					err := cctvwall.FirstPreviewFrame(read, dev, credential)
					stop()
					if err == nil || cctvprov.AuthenticationFailed(err) {
						a.power.mu.Lock()
						if err == nil {
							elapsed := fmt.Sprintf("%.2f 秒", time.Since(start).Seconds())
							a.power.state.Media = elapsed
							if a.power.state.Response == "等待应答" {
								a.power.state.Response = elapsed
							}
						} else {
							a.power.state.Media = "视频鉴权未通过"
						}
						a.power.mu.Unlock()
						return
					}
					if !nextPowerAttempt(ctx) {
						return
					}
				}
			}()
		}
		wg.Wait()
		a.power.mu.Lock()
		defer a.power.mu.Unlock()
		a.power.state.Active = false
		a.power.state.Status = "计时结束"
		if ctx.Err() == context.DeadlineExceeded {
			a.power.state.Status = "计时已超时"
		} else if ctx.Err() != nil {
			a.power.state.Status = "已停止"
		}
	}()
	return nil
}
func nextPowerAttempt(ctx context.Context) bool {
	timer := time.NewTimer(time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
