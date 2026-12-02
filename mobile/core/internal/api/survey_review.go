package api

import (
	"errors"
	"net/http"
	"sync"
	"time"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/roster"
	"netpulse.mobile/internal/site"
)

type surveyScope struct {
	site, network, adapter, address, gateway, target, mode string
	index, prefix                                          int
	generation                                             uint64
}
type surveyRead struct {
	media       map[string]bool
	scope       surveyScope
	link        network.Interface
	receipt, at string
	identities  []observedID
	devices     []roster.Device
}
type surveyBaseline struct {
	at         string
	base, last []observedID
}
type surveySessions struct {
	mu      sync.Mutex
	current *surveyRead
	// Session baselines survive switching tools within the running field app.
	bases map[surveyScope]surveyBaseline
}

func (s *surveySessions) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = nil
}
func (s *surveySessions) record(gen uint64, p site.Package, link network.Interface, networkKey, mode string, r *network.Report) error {
	if !r.Completed || len(r.Warnings) > 0 || networkKey == "" || link.Name == "" {
		return nil
	}
	id, e := fabricID()
	if e != nil {
		return e
	}
	scope := surveyScope{site: p.Project.ID, network: networkKey, adapter: link.Name, address: link.IP, gateway: link.Gateway, index: link.Index, prefix: link.Prefix, target: r.Scope, mode: mode, generation: gen}
	read := surveyRead{media: map[string]bool{}, scope: scope, link: link, receipt: id, at: time.Now().UTC().Format(time.RFC3339Nano)}
	type ipMAC struct{ ip, mac string }
	aliases := map[ipMAC][]string{}
	for _, a := range p.Assets {
		mac := site.UnicastMAC(a.Device.MAC)
		if a.NetworkKey == networkKey && a.Name != "" && mac != "" {
			k := ipMAC{a.Device.IP, mac}
			aliases[k] = append(aliases[k], a.Name)
		}
	}
	siteNotes := map[string]string{}
	for _, reservation := range p.Reservations {
		if reservation.Note != "" {
			siteNotes[reservation.IP] = reservation.Note
		}
	}
	for _, d := range r.Devices {
		if d.State != "online" && d.State != "up" {
			continue
		}
		identity := observedIdentity(d)
		read.identities = append(read.identities, identity)
		names := aliases[ipMAC{d.IP, identity.MAC}]
		if note := siteNotes[d.IP]; note != "" {
			names = append(names, note)
		}
		read.devices = append(read.devices, roster.Device{IP: d.IP, MAC: identity.MAC, Serial: identity.Serial, Name: d.Name, KnownNames: names, Ambiguous: d.IdentityAmbiguous && identity.MAC != ""})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = &read
	r.Receipt = id
	if base, ok := s.bases[scope]; ok {
		r.BaselineAt = base.at
		r.ArrivalLabels = arrivalLabels(base.base, base.last, read.identities)
		base.last = read.identities
		s.bases[scope] = base
	}
	return nil
}
func (s *Server) surveyReview(r *http.Request, path string) (any, error) {
	var q struct{ Receipt, Text string }
	if e := parse(r, &q); e != nil {
		return nil, e
	}
	project, gen := s.store.Snapshot()
	p := &s.surveys
	p.mu.Lock()
	defer p.mu.Unlock()
	read := p.current
	if q.Receipt == "" || read == nil || read.receipt != q.Receipt || read.scope.generation != gen || read.scope.site != project.Project.ID {
		return nil, errors.New("这次扫描结果已过期，请在当前现场重新扫描")
	}
	links := s.net.Links()
	link, err := surveyLink(links, read.scope.mode, read.link.Name, read.link.IP)
	if err != nil || surveyNetworkKey(links, link) != read.scope.network || link.Prefix != read.link.Prefix || link.NetworkID != read.link.NetworkID || link.Index != read.link.Index || link.Gateway != read.link.Gateway {
		return nil, errors.New("当前网卡或网络已切换，请重新扫描")
	}
	if path == "survey/baseline" {
		if p.bases == nil {
			p.bases = map[surveyScope]surveyBaseline{}
		}
		// Drop baselines from replaced project generations and cap the number
		// of remembered ranges on small field testers.
		for key := range p.bases {
			if key.generation != gen || key.site != project.Project.ID {
				delete(p.bases, key)
			}
		}
		if _, ok := p.bases[read.scope]; !ok && len(p.bases) >= 32 {
			var oldest surveyScope
			var stamp string
			for key, b := range p.bases {
				if stamp == "" || b.at < stamp {
					oldest, stamp = key, b.at
				}
			}
			delete(p.bases, oldest)
		}
		p.bases[read.scope] = surveyBaseline{at: read.at, base: read.identities, last: read.identities}
		return struct {
			BaselineAt string `json:"baselineAt"`
		}{read.at}, nil
	}
	points, e := roster.Parse(q.Text)
	if e != nil {
		return nil, e
	}
	return roster.Compare(points, read.devices, read.media), nil
}
