package api

import (
	"errors"
	"net/http"
	"netpulse.mobile/internal/fieldserv"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/toolbox"
)

type fieldStatus struct {
	Share fieldserv.ShareState `json:"share"`
	Morse bool                 `json:"morse"`
}

func (s *Server) fieldStatus() fieldStatus { return fieldStatus{s.share.Status(), s.lamp.Running()} }

func (s *Server) fieldToolsRequest(r *http.Request, action string) (any, error) {
	switch action {
	case "status":
		return s.fieldStatus(), nil
	case "share/file":
		return s.share.File(r.URL.Query().Get("name"), r.Body)
	case "share/stop":
		s.share.StopShare()
		return s.fieldStatus(), nil
	case "morse/stop":
		s.lamp.Stop()
		return s.fieldStatus(), nil
	}
	var q struct {
		CIDR, MAC, Before, After, Adapter, Source, Target, Code string
		Bits                                                    *int
		Port, Seconds, Minutes                                  int
		SingleUse                                               bool
		Authorized                                              bool
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	switch action {
	case "subnet":
		return toolbox.CIDR(q.CIDR, q.Bits)
	case "oui":
		return toolbox.MAC(networkinput.Normalize(q.MAC))
	case "diff":
		return toolbox.Diff(q.Before, q.After)
	}
	link, err := toolbox.LAN(s.net.Links(), q.Adapter, q.Source)
	if err != nil {
		return nil, err
	}
	if !q.Authorized {
		return nil, errors.New("请确认操作的是有权维护的局域网设备")
	}
	switch action {
	case "share/start":
		return s.share.StartShareAt(link, q.Port, q.Minutes, q.Code, q.SingleUse)
	case "ports":
		return toolbox.Ports(r.Context(), link, q.Target)
	case "wol":
		err := toolbox.Wake(r.Context(), link, networkinput.Normalize(q.MAC))
		if err != nil {
			return nil, err
		}
		return map[string]string{"message": "已发送一个唤醒包。请检查设备是否开机。"}, nil
	case "morse":
		n, err := s.lamp.Morse(r.Context(), link, q.Target, q.Seconds)
		if err != nil {
			return nil, err
		}
		return map[string]int{"sent": n}, nil
	default:
		return nil, errors.New("未知现场工具")
	}
}
