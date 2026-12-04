// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"fmt"
	"strings"
	"time"
)

type activityDetail struct {
	Kind      string `json:"kind"`
	StartedAt int64  `json:"startedAt"`
	Target    string `json:"target"`
	Progress  string `json:"progress,omitempty"`
}

// This display view is separate from the boolean snapshot used by the Android service.
func (s *Server) activityDetails() []activityDetail {
	rows := []activityDetail{}
	add := func(kind string, at int64, target, progress string) {
		rows = append(rows, activityDetail{kind, at, target, progress})
	}
	if v := s.share.Status(); v.Running {
		add("share", v.StartedAt, v.Name, "")
	}
	if target, at := s.lamp.Activity(); at > 0 {
		add("morse", at, target, "")
	}
	s.measure.mu.Lock()
	if v := s.measure.speed; v.Running {
		add("speed", v.StartedAt, v.target, "")
	}
	if v := s.measure.lan; v.Running && s.measure.ticket != nil {
		add("lan-server", v.StartedAt, s.measure.ticket.Listen, "")
	}
	if v := s.measure.ghost; v.Running {
		target := "四个监测点"
		if v.Config != nil {
			target = strings.Join(v.Config.Targets, ", ")
		}
		add("ghost", v.StartedAt, target, fmt.Sprintf("已采样 %d 次", v.Count))
	}
	s.measure.mu.Unlock()
	if v := s.batchPing.Status(); v.Running && len(v.Rows) > 0 {
		target := v.Rows[0].IP
		if len(v.Rows) > 1 {
			target = fmt.Sprintf("%s 等 %d 个目标", target, len(v.Rows))
		}
		add("batch", v.StartedAt, target, fmt.Sprintf("已探测 %d 轮", v.Rounds))
	}
	if v := s.capture.snapshot(); v.Running {
		add("capture", v.Started, v.Key, "")
	}
	if v := s.power.snapshot(); v.Running {
		parts := strings.Split(v.Key, "/")
		add("power", v.Started, parts[len(parts)-1], "")
	}
	if v := s.wall.Status(); v.Active {
		add("video", v.StartedAt, v.Target, "")
	}
	if v := s.drop.View(); v.Active {
		add("drop", v.StartedAt, strings.Join(v.Addresses, ", "), "")
	}
	if v := s.bench.manager.SinkStatus(); v.Running {
		add("sink", v.StartedAt, fmt.Sprintf("%s:%d", v.Listen, v.BasePort), "")
	}
	if v := s.bench.manager.ProbeStatus(); v.Running {
		add("bench", v.StartedAt, v.Target, fmt.Sprintf("%d/%d", v.Samples, v.Total))
	}
	if at, active := s.sentinel.Activity(); active {
		add("overnight", at, "分段异常时间轴", "")
	}
	if v := s.watchDiag.Status(); v.Running {
		kind := "watchdiag"
		if v.Mode == "segment" {
			kind = "watchdiag-segment"
		}
		add(kind, v.StartedAt, v.Stage, "")
	}
	link := s.lanBench.Activity()
	if v := link.Listener; v != nil {
		add("lanbench-rx", v.StartedAt, fmt.Sprintf("监听中 :%d", v.Port), "")
	}
	if v := link.Client; v.Running {
		add("lanbench", v.StartedAt, v.Target, fmt.Sprintf("%.0f Mbps", v.Progress.Mbps))
	}
	load := s.routeLoad.View(nil, "")
	if load.Client.Running {
		add("routeload", load.Client.StartedAt, "", "")
	}
	if v := load.Listener; v != nil {
		add("routeload-rx", v.StartedAt, v.Address, "")
	}
	if v := s.l3.Status(); v.Running {
		started, _ := time.Parse(time.RFC3339Nano, v.Started)
		add("l3", started.UnixMilli(), fmt.Sprintf("%d/%d 个地址", v.Done, v.Total), "")
	}
	return rows
}
