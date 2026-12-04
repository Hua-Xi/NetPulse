// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"netpulse.mobile/internal/watchdiag"
	"time"
)

func fieldEcho(source string) watchdiag.Echo {
	return func(ctx context.Context, target string) watchdiag.Point {
		rtt, e := lanBenchEcho(ctx, source, target)
		var timeout net.Error
		missing := errors.Is(e, context.DeadlineExceeded) || (errors.As(e, &timeout) && timeout.Timeout())
		return watchdiag.Point{OK: e == nil, Unknown: e != nil && !missing, RTT: float64(rtt) / float64(time.Millisecond)}
	}
}
func (s *Server) watchField(r *http.Request, action string) (any, error) {
	var q watchdiag.FieldRequest
	if e := parse(r, &q); e != nil {
		return nil, e
	}
	root := s.store.Directory()
	site, _ := s.store.CaptureIdentity()
	switch action {
	case "sentinel-stop":
		s.sentinel.Stop(false)
		return true, nil
	case "sentinel-view":
		return s.sentinel.View(root, site, q.Source)
	case "platform":
		return s.watchDiag.Platform(site, q.Source, q.File)
	case "html":
		v, e := s.sentinel.View(root, site, q.Source)
		if e != nil {
			return nil, e
		}
		return s.watchDiag.HTML(site, q.Source, q.Masked, v, s.lanBench.Activity().Client)
	case "sentinel-start":
		for _, nic := range s.net.Links().Interfaces {
			if nic.IP == q.Source && (q.Adapter == 0 || q.Adapter == nic.Index) {
				return true, s.sentinel.Start(root, site, nic.IP, q.Sentinel, fieldEcho(nic.IP))
			}
		}
		return nil, errors.New("当前网卡已变化，请重新选择现场 IPv4")
	}
	return nil, errors.New("未知现场报告操作")
}
