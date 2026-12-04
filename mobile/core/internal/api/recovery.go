package api

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/networkinput"

	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/recovery"
)

func (s *Server) recovery(r *http.Request, op string) (any, error) {
	if op == "check-receipt" {
		raw, err := io.ReadAll(io.LimitReader(r.Body, recovery.XMLLimit+1))
		if err != nil {
			return nil, err
		}
		defer clear(raw)
		format, err := cctv.SADPReceiptFormat(raw, networkinput.Normalize(r.URL.Query().Get("serial")))
		if err != nil {
			return nil, err
		}
		return map[string]string{"format": format}, nil
	}
	if op == "check-xml" {
		raw, err := io.ReadAll(io.LimitReader(r.Body, recovery.XMLLimit+1))
		if err != nil {
			return nil, err
		}
		return recovery.InspectXML(raw, networkinput.Normalize(r.URL.Query().Get("serial")))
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

type cameraLink struct {
	name, networkID string
	index           int
}

func selectedCameraLink(links network.Links, adapter, source string) (cameraLink, error) {
	ip, err := netip.ParseAddr(source)
	missing := errors.New("请选择已连接的 Wi-Fi 或有线 IPv4 网卡")
	if err != nil || adapter == "" || !ip.Is4() || ip.IsLoopback() || !(ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast()) {
		return cameraLink{}, missing
	}
	for _, a := range links.Interfaces {
		if a.Name != adapter || a.IP != source || a.Transport == "vpn" || a.Transport == "cellular" {
			continue
		}
		index := a.Index
		if index == 0 {
			// Older native snapshots do not provide an interface index.
			if nic, err := net.InterfaceByName(adapter); err == nil {
				index = nic.Index
			}
		}
		if index > 0 {
			return cameraLink{name: adapter, networkID: a.NetworkID, index: index}, nil
		}
	}
	return cameraLink{}, missing
}

// Local recovery uses one selected interface and camera. The returned challenge
// is sent only to this request and is never added to the project or peer catalog.
func (s *Server) localSADPRecovery(r *http.Request, read func(context.Context, *net.Interface, string, net.IP) (cctv.SADPWireResult, error)) (any, error) {
	var q struct{ Adapter, Source, MAC, Serial, Model string }
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	link, err := selectedCameraLink(s.net.Links(), q.Adapter, q.Source)
	if err != nil {
		return nil, err
	}
	result, err := read(r.Context(), &net.Interface{Name: link.name, Index: link.index}, q.MAC, net.ParseIP(q.Source).To4())
	if err != nil {
		return nil, err
	}
	current, err := selectedCameraLink(s.net.Links(), q.Adapter, q.Source)
	if err != nil || current != link {
		return nil, errors.New("读取期间现场网卡已切换，请重新选择摄像头")
	}
	q.Serial = networkinput.Normalize(q.Serial)
	result = result.WithRecoveryIdentity(q.Model, q.Serial)
	challenge := result.Challenge
	if challenge == "" {
		challenge = result.QRText
	}
	result.XML400, err = cctv.BuildSADP400File(challenge, q.Serial)
	if err != nil {
		result.XML400Error = err.Error()
	}
	return result, nil
}

func (s *Server) localSADPWrite(r *http.Request, op string, write func(context.Context, *net.Interface, string, net.IP, string, string, string) error) (any, error) {
	if r.Method != http.MethodPost {
		return nil, errors.New("请从设备操作页提交写入")
	}
	var q struct {
		Adapter, Source, MAC, Password, Code string
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	if err := cctv.ValidateSADPWrite(op, q.Password, q.Code); err != nil {
		return nil, err
	}
	link, err := selectedCameraLink(s.net.Links(), q.Adapter, q.Source)
	if err != nil {
		return nil, err
	}
	if err := write(r.Context(), &net.Interface{Name: link.name, Index: link.index}, q.MAC, net.ParseIP(q.Source).To4(), op, q.Password, q.Code); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *Server) localSADPReceiptReset(r *http.Request,
	write func(context.Context, *net.Interface, string, net.IP, string, string, []byte) error) (any, error) {
	var q struct {
		Adapter, Source, MAC, Serial, Password string
		Receipt                                []byte
		Confirmed                              bool
	}
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	defer clear(q.Receipt)
	if !q.Confirmed {
		return nil, errors.New("请先确认回执单次提交")
	}
	link, err := selectedCameraLink(s.net.Links(), q.Adapter, q.Source)
	if err != nil {
		return nil, err
	}
	err = write(r.Context(), &net.Interface{Name: link.name, Index: link.index}, q.MAC,
		net.ParseIP(q.Source).To4(), networkinput.Normalize(q.Serial), q.Password, q.Receipt)
	switch {
	case err == nil:
		return map[string]string{"status": "success"}, nil
	case errors.Is(err, cctv.ErrSADPReceiptRejected):
		result := map[string]string{"status": "rejected", "detail": err.Error()}
		var refused *cctv.SADPRejection
		if errors.As(err, &refused) {
			result["reason"] = refused.Reason
		}
		return result, nil
	case errors.Is(err, cctv.ErrSADPReceiptUnconfirmed):
		return map[string]string{"status": "unconfirmed", "detail": err.Error()}, nil
	default:
		return nil, err
	}
}

func sadp400Zip(r *http.Request) (any, error) {
	var items []cctv.Request400
	if err := parse(r, &items); err != nil {
		return nil, err
	}
	name, data, err := cctv.Export400ZIP(items)
	if err != nil {
		return nil, err
	}
	return struct {
		Name string `json:"name"`
		Data []byte `json:"data"`
	}{name, data}, nil
}
