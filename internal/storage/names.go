package storage

import (
	"context"
	"netpulse/internal/discovery"
	"netpulse/internal/scanner"
	"strings"
)

func (s *Store) MergeNames(ctx context.Context, r *scanner.Report) error {
	keys, e := s.DocumentNames(ctx, "discovery_totals")
	if e != nil {
		return e
	}
	type found struct {
		device discovery.Device
		at     string
	}
	byIP := map[string]found{}
	byMAC := map[string]found{}
	for _, k := range keys {
		var d discovery.Result
		if e = s.Document(ctx, "discovery_totals", k, &d); e != nil {
			return e
		}
		for _, v := range d.Devices {
			if v.Model == "" {
				continue
			}
			x := found{v, d.At}
			if v.IP != "" && d.At >= byIP[v.IP].at {
				byIP[v.IP] = x
			}
			mac := strings.ToLower(v.MAC)
			if mac != "" && d.At >= byMAC[mac].at {
				byMAC[mac] = x
			}
		}
	}
	for i := range r.Hosts {
		h := &r.Hosts[i]
		x := byMAC[strings.ToLower(h.MAC)].device
		if x.Model == "" {
			x = byIP[h.Address].device
			if h.MAC != "" && x.MAC != "" && !strings.EqualFold(x.MAC, h.MAC) {
				continue
			}
		}
		if x.Model != "" {
			h.Name = x.Model
			if h.Vendor == "" {
				h.Vendor = x.Vendor
			}
		}
	}
	return nil
}

func cleanLabels(h *scanner.Host) {
	if h == nil {
		return
	}
	if h.Kind == "类型待核实" {
		h.Kind = ""
	}
	h.Discovery = strings.ReplaceAll(h.Discovery, "有可达证据", "在线")
	h.Discovery = strings.ReplaceAll(h.Discovery, "待核实", "无响应")
}
