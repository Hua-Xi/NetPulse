package api

import (
	"errors"
	"io"
	"net/http"

	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/recovery"
)

func (s *Server) recovery(r *http.Request, op string) (any, error) {
	if op == "check-xml" {
		raw, err := io.ReadAll(io.LimitReader(r.Body, recovery.XMLLimit+1))
		if err != nil {
			return nil, err
		}
		root, err := recovery.XML(raw)
		if err != nil {
			return nil, err
		}
		return map[string]string{"root": root}, nil
	}
	if op != "list" && op != "xml" && op != "qr" {
		return nil, errors.New("未知材料操作")
	}
	var q struct {
		Adapter, Source, Session string
		Item                     lanlink.Material
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	peer, err := s.currentPeer(q.Adapter, q.Source)
	if err != nil {
		return nil, err
	}
	var result any
	if op == "list" {
		list, e := peer.client.RecoveryList(r.Context())
		if e != nil {
			return nil, e
		}
		result = struct {
			Session string `json:"session"`
			lanlink.MaterialList
		}{peer.id, list}
	} else {
		if q.Session == "" || q.Session != peer.id || q.Item.Kind != op {
			return nil, errors.New("配对或所选材料已变化，请重新读取目录")
		}
		data, typ, e := peer.client.RecoveryFile(r.Context(), q.Item)
		if e != nil {
			return nil, e
		}
		result = struct {
			Data      []byte `json:"data"`
			MediaType string `json:"mediaType"`
		}{data, typ}
	}
	current, err := s.currentPeer(q.Adapter, q.Source)
	if err != nil || current.client != peer.client || current.id != peer.id {
		return nil, errors.New("取件期间网卡、现场或配对电脑已变化，请重新读取目录")
	}
	return result, nil
}
