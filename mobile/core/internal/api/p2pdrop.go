// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"errors"
	"net/http"
	"netpulse.mobile/internal/p2pdrop"
	"path/filepath"
)

func (s *Server) dropCommand(r *http.Request, op string) (any, error) {
	var q struct {
		Address, Text, ID, Name, IP string
		Accept, Enabled             bool
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	switch op {
	case "start":
		var links []p2pdrop.Interface
		for _, nic := range s.net.Links().Interfaces {
			links = append(links, p2pdrop.Interface{Index: nic.Index, Name: nic.Name, IP: nic.IP, Bits: nic.Prefix})
		}
		e := s.drop.Start(filepath.Join(s.store.Directory(), "p2pdrop"), "", "android", "1.3.0", links...)
		if e == nil {
			s.drop.Hint(q.IP)
		}
		return s.drop.View(), e
	case "stop":
		s.drop.Stop()
	case "notices":
		return s.drop.Notices(), nil
	case "status":
		return s.drop.View(), nil
	case "connect":
		return s.drop.Connect(q.Address)
	case "text":
		return s.drop.Send(q.Address, "", "", q.Text, false)
	case "file":
		p, e := s.drop.Outbox(q.ID, q.Name)
		if e != nil {
			return nil, e
		}
		return s.drop.Send(q.Address, q.Name, p, "", true)
	case "decide":
		return true, s.drop.Decide(q.ID, q.Accept)
	case "cancel":
		s.drop.Cancel(q.ID)
	case "auto":
		s.drop.Auto(q.Enabled)
	default:
		return nil, errors.New("未知快传操作")
	}
	return true, nil
}
