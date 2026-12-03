// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"errors"
	"net/http"
	"time"
)

type powerStep struct {
	State  string `json:"state"`
	Detail string `json:"detail"`
	MS     *int64 `json:"ms,omitempty"`
}

func (s *Server) powerTask(r *http.Request, action string) (any, error) {
	if action == "status" {
		return s.power.snapshot(), nil
	}
	if action == "stop" {
		s.power.stop(false)
		return true, nil
	}
	var q powerQuery
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	if _, err := s.powerScope(q); err != nil {
		return nil, err
	}
	return s.power.start(q.Receipt+"/"+q.IP, 2*time.Minute, func(ctx context.Context, emit func(any)) (any, error) {
		start := time.Now()
		stages := map[string]powerStep{"discovery": {State: "waiting", Detail: "等待设备应答"}, "management": {State: "waiting", Detail: "等待管理端口"}, "media": {State: "waiting", Detail: "等待视频首帧"}}
		if q.User == "" || q.Password == "" {
			stages["media"] = powerStep{State: "untested", Detail: "未提供授权视频凭据"}
		}
		publish := func() {
			copySteps := make(map[string]powerStep, len(stages))
			for k, v := range stages {
				copySteps[k] = v
			}
			emit(copySteps)
		}
		publish()
		type update struct {
			stage string
			read  powerReading
			err   error
		}
		for {
			count := 0
			updates := make(chan update, 3)
			for name, v := range stages {
				if v.State == "waiting" {
					count++
					go func(stage string) { val, err := s.readPowerStage(ctx, q, stage); updates <- update{stage, val, err} }(name)
				}
			}
			if count == 0 {
				return nil, nil
			}
			var failure error
			for i := 0; i < count; i++ {
				v := <-updates
				if v.err != nil {
					failure = v.err
					continue
				}
				step := powerStep{State: v.read.State, Detail: v.read.Detail}
				if v.read.Responded || v.read.State == "ok" {
					ms := v.read.AtMS - start.UnixMilli()
					if ms < 0 {
						ms = 0
					}
					step.MS = &ms
					prev := stages["discovery"]
					if prev.MS == nil || ms < *prev.MS {
						stages["discovery"] = powerStep{State: "ok", Detail: v.read.Detail, MS: &ms}
					}
				}
				if v.read.State == "ambiguous" {
					failure = errors.New(v.read.Detail)
				}
				if stages[v.stage].State == "waiting" {
					stages[v.stage] = step
				}
				publish()
			}
			if failure != nil {
				return nil, failure
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(1200 * time.Millisecond):
			}
		}
	})
}
