package api

import (
	"context"
	"net/http"
	"netpulse.mobile/internal/site"
)

func (s *Server) mapRequest(r *http.Request, path string) (any, error) {
	if path == "map/probe" {
		var q struct {
			Revision string `json:"revision"`
		}
		if e := parse(r, &q); e != nil {
			return nil, e
		}
		return s.store.ProbePins(r.Context(), q.Revision, func(ctx context.Context, ip string) (string, error) {
			res, e := s.net.Probe(ctx, ip, 0)
			if e != nil {
				return "unknown", e
			}
			if res.Online {
				return "online", nil
			}
			if res.Unavailable {
				return "unknown", nil
			}
			return "offline", nil
		})
	}
	if path == "map/status" {
		return s.store.MapStatus(), nil
	}
	if r.Method == http.MethodGet {
		return s.store.ReadMap()
	}
	update, err := site.DecodeMapUpdate(r.Body)
	if err != nil {
		return nil, err
	}
	return s.store.SaveMap(update)
}
