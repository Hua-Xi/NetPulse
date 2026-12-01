package api

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/toolbox"
	"netpulse.mobile/internal/topology"
	"slices"
	"sync"
	"time"
)

type peerStatus struct {
	Paired bool   `json:"paired"`
	Origin string `json:"origin,omitempty"`
	lanlink.Capabilities
}
type peerLink struct {
	adapter    string
	scope      netip.Prefix
	networkID  string
	generation uint64
}
type pairedSession struct {
	id      string
	key     peerLink
	client  *lanlink.Client
	status  peerStatus
	expires time.Time
}
type mobilePeer struct {
	mu      sync.Mutex
	session pairedSession
}

func (p *mobilePeer) clear() { p.mu.Lock(); defer p.mu.Unlock(); p.replace(pairedSession{}) }
func (p *mobilePeer) replace(next pairedSession) {
	if p.session.client != nil {
		p.session.client.Close()
	}
	p.session = next
}
func (s *Server) peerKey(adapter, source string) (peerLink, error) {
	links := s.net.Links()
	scope, err := toolbox.LAN(links, adapter, source)
	if err != nil {
		return peerLink{}, err
	}
	_, generation := s.store.CaptureIdentity()
	for _, v := range links.Interfaces {
		if v.Name == adapter && v.IP == source {
			return peerLink{adapter, scope, v.NetworkID, generation}, nil
		}
	}
	return peerLink{}, errors.New("现场网卡已切换")
}
func (s *Server) pairPeer(ctx context.Context, origin, pin, adapter, source string) (peerStatus, error) {
	key, err := s.peerKey(adapter, source)
	if err != nil {
		return peerStatus{}, err
	}
	client, err := lanlink.Pair(ctx, origin, pin, key.scope)
	if err != nil {
		return peerStatus{}, err
	}
	caps, err := client.Capabilities(ctx)
	if err != nil {
		client.Close()
		return peerStatus{}, err
	}
	current, err := s.peerKey(adapter, source)
	if err != nil || current != key {
		client.Close()
		return peerStatus{}, errors.New("配对期间现场或网卡已切换")
	}
	u, _ := url.Parse(origin)
	st := peerStatus{true, "http://" + u.Host, caps}
	s.peer.mu.Lock()
	defer s.peer.mu.Unlock()
	id, err := fabricID()
	if err != nil {
		client.Close()
		return peerStatus{}, err
	}
	s.peer.replace(pairedSession{id: id, key: key, client: client, status: st, expires: time.Now().Add(15 * time.Minute)})
	return st, nil
}
func (s *Server) currentPeer(adapter, source string) (pairedSession, error) {
	key, err := s.peerKey(adapter, source)
	if err != nil {
		return pairedSession{}, err
	}
	s.peer.mu.Lock()
	defer s.peer.mu.Unlock()
	v := s.peer.session
	if v.client == nil || v.key != key || !time.Now().Before(v.expires) {
		return pairedSession{}, errors.New("请在同网段直传中重新配对电脑")
	}
	return v, nil
}
func (s *Server) pairedPeer(adapter, source string) (*lanlink.Client, error) {
	peer, e := s.currentPeer(adapter, source)
	return peer.client, e
}
func (s *Server) peerProbe(ctx context.Context, adapter, source, action string, seconds int) (lanlink.ProbeResult, error) {
	peer, e := s.currentPeer(adapter, source)
	if e != nil {
		return lanlink.ProbeResult{}, e
	}
	if !peer.status.Probe || !slices.Contains(peer.status.Actions, action) {
		return lanlink.ProbeResult{}, errors.New("已配对电脑没有开放这项只读探针")
	}
	result, e := peer.client.Probe(ctx, action, seconds)
	if e != nil {
		return result, e
	}
	if result.Report.State != "complete" {
		return result, nil
	}
	id, e := fabricID()
	if e != nil {
		return result, e
	}
	u, _ := url.Parse(peer.status.Origin)
	networkKey := ""
	if peer.key.networkID != "" {
		networkKey = peer.key.scope.Masked().String() + "@" + peer.key.networkID
	}
	// Tie the sample to the adapter actually used to reach the peer, even on a
	// field tester with both Ethernet and Wi-Fi active.
	scan := site.Scan{ID: id, Time: time.Now().UTC().Format(time.RFC3339Nano), NetworkKey: networkKey, Scope: peer.key.scope.Masked().String(), Source: "电脑委托 · " + action}
	selected := network.Links{}
	for _, v := range s.net.Links().Interfaces {
		if v.Name == adapter && v.IP == source {
			selected.Interfaces = append(selected.Interfaces, v)
		}
	}
	current, e := s.currentPeer(adapter, source)
	if e != nil || current.client != peer.client {
		return result, errors.New("观测期间现场、网卡或配对电脑已切换")
	}
	e = s.store.UpdateAtGeneration(peer.key.generation, func(p *site.Package) error {
		topology.RecordPeerSurvey(p, selected, u.Hostname(), scan, result)
		return nil
	})
	return result, e
}
