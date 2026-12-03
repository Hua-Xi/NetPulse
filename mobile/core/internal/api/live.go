package api

import (
	"encoding/base64"
	"errors"
	"net/http"
	"netpulse.mobile/internal/cctv"
)

func (s *Server) live(r *http.Request, op string) (any, error) {
	if op == "status" {
		return s.wall.Status(), nil
	}
	var in struct {
		Device     cctv.Device
		Main, H264 bool
		ID         string
	}
	if e := parse(r, &in); e != nil {
		return nil, e
	}
	switch op {
	case "compat":
		return s.wall.Compatible(in.ID)
	case "start":
		return s.wall.Start(in.Device, in.Main, in.H264)
	case "stop":
		s.wall.Stop()
	case "touch":
		s.wall.Touch(in.ID)
	case "capture":
		b, e := s.wall.Capture(r.Context(), in.ID)
		if e != nil {
			return nil, e
		}
		return map[string]string{"image": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)}, nil
	default:
		return nil, errors.New("未知预览操作")
	}
	return s.wall.Status(), nil
}
