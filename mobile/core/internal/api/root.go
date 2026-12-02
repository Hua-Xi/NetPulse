package api

import (
	"errors"
	"net/http"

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
			s.root.Close()
		}
		return s.rootStatus(), nil
	case "root/run":
		var q rootprobe.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		return s.root.Call(r.Context(), q)
	}
	return nil, errors.New("未知 Root 操作")
}
