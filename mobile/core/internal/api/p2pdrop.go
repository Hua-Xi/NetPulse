// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"errors"
	"net/http"
	"netpulse.mobile/internal/networkinput"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"netpulse.mobile/internal/p2pdrop"
)

func (s *Server) dropCommand(r *http.Request, op string) (any, error) {
	var q struct {
		Address, Text, ID, Name, IP string
		Accept, Enabled             bool
		Files                       []struct{ ID, Name, Problem string }
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	q.Address = networkinput.Normalize(q.Address)
	q.IP = networkinput.Normalize(q.IP)
	switch op {
	case "start":
		var links []p2pdrop.Interface
		for _, nic := range s.net.Links().Interfaces {
			links = append(links, p2pdrop.Interface{Index: nic.Index, Name: nic.Name, IP: nic.IP, Bits: nic.Prefix})
		}
		e := s.drop.Start(filepath.Join(s.store.Directory(), "p2pdrop"), androidDropName(os.Getenv("NETPULSE_DEVICE_MODEL")), "android", "1.8.1", links...)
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
	case "forget":
		return true, s.drop.Forget(q.Address)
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
	case "files":
		if len(q.Files) == 0 || len(q.Files) > p2pdrop.MaxQueueFiles {
			return nil, errors.New("一次可选择 1 至 10 个文件")
		}
		files := make([]p2pdrop.QueuedFile, 0, len(q.Files))
		for _, item := range q.Files {
			f := p2pdrop.QueuedFile{Name: item.Name, Problem: item.Problem}
			if f.Problem == "" {
				p, err := s.drop.Outbox(item.ID, item.Name)
				if err != nil {
					f.Problem = err.Error()
				} else {
					f.Path, f.RemoveSource = p, true
				}
			}
			files = append(files, f)
		}
		return true, s.drop.QueueFiles(q.Address, files)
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

// Match the byte limit enforced by the discovery receiver, preserving UTF-8.
func androidDropName(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return "android"
	}
	if len(model) > 160 {
		end := 160
		for !utf8.RuneStart(model[end]) {
			end--
		}
		return model[:end]
	}
	return model
}
