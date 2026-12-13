package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/netip"

	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/toolbox"
)

func (s *Server) link(r *http.Request) (any, error) {
	var q struct {
		Origin, PIN, Kind, Direction, Adapter, Source, Data, Action string
		Seconds                                                     int
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	var err error
	var scope netip.Prefix
	if q.Direction == "disconnect" {
		s.peer.clear()
		return map[string]bool{"paired": false}, nil
	}
	if q.Direction != "restore" {
		scope, err = toolbox.LAN(s.net.Links(), q.Adapter, q.Source)
		if err != nil {
			return nil, err
		}
	}
	transfer := func(data []byte) ([]byte, error) {
		if q.PIN != "" || q.Origin != "" {
			return lanlink.Exchange(r.Context(), q.Origin, q.PIN, q.Kind, data, scope)
		}
		c, e := s.pairedPeer(q.Adapter, q.Source)
		if e != nil {
			return nil, e
		}
		return c.Document(r.Context(), q.Kind, data)
	}
	switch q.Direction {
	case "pair":
		return s.pairPeer(r.Context(), q.Origin, q.PIN, q.Adapter, q.Source)
	case "status":
		session, err := s.currentPeer(q.Adapter, q.Source)
		if err != nil {
			return peerStatus{}, nil
		}
		return session.status, nil
	case "probe":
		return s.peerProbe(r.Context(), q.Adapter, q.Source, q.Action, q.Seconds)
	case "push":
		var data []byte
		if q.Kind == "site" {
			data, err = json.Marshal(s.store.Export())
		} else {
			data, err = base64.StdEncoding.DecodeString(q.Data)
		}
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, errors.New("没有可发送的文档")
		}
		_, err = transfer(data)
		return map[string]bool{"ok": err == nil}, err
	case "pull":
		got, err := transfer(nil)
		if err != nil {
			return nil, err
		}
		return map[string]string{"data": base64.StdEncoding.EncodeToString(got)}, nil
	case "restore":
		data, err := base64.StdEncoding.DecodeString(q.Data)
		if err != nil {
			return nil, err
		}
		p, err := site.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if err = s.store.Import(p); err != nil {
			return nil, err
		}
		s.resetFieldSessions()
		return p.Project, nil
	}
	return nil, errors.New("未知联动操作")
}
