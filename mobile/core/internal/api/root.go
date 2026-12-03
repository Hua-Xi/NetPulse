package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"netpulse.mobile/internal/rootprobe"
)

func (s *Server) rootStatus() map[string]bool {
	return map[string]bool{"enabled": s.root.Status(), "available": rootprobe.Available()}
}

func (s *Server) handleRoot(r *http.Request, path string) (any, error) {
	switch path {
	case "root/status":
		return s.rootStatus(), nil
	case "root/toggle":
		var q struct{ Enabled bool }
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if q.Enabled {
			if err := s.root.Enable(r.Context()); err != nil {
				return nil, err
			}
		} else {
			s.capture.clear()
			s.captureFile.close()
			s.root.Close()
		}
		return s.rootStatus(), nil
	case "root/capture-status":
		v := s.capture.snapshot()
		rev, _ := strconv.ParseUint(r.URL.Query().Get("revision"), 10, 64)
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		if rev != v.Revision {
			after = 0
		}
		v.Result = s.captureFile.view(v.Revision, after)
		return v, nil
	case "root/capture-result":
		return s.capture.snapshot(), nil
	case "root/capture-file":
		var query struct{ Revision uint64 }
		if err := parse(r, &query); err != nil {
			return nil, err
		}
		state := s.capture.snapshot()
		if state.Running || state.Revision != query.Revision {
			return nil, errors.New("请等待当前抓包完成并核对申请轮次")
		}
		return s.captureFile.data(query.Revision)
	case "root/capture-start":
		var q rootprobe.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if !q.Capture || (q.Action != "radar" && q.Action != "l2scan") {
			return nil, errors.New("请选择抓包任务")
		}
		return s.capture.start(q.Adapter, 2*time.Minute, func(ctx context.Context, _ func(any)) (any, error) {
			if e := s.captureFile.begin(s.store.Directory(), s.capture.snapshot().Revision); e != nil {
				return nil, e
			}
			return s.root.Capture(ctx, q, s.captureFile.appendBlock)
		})
	case "root/run":
		var q rootprobe.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		return s.root.Call(r.Context(), q)
	}
	return nil, errors.New("未知 Root 操作")
}
