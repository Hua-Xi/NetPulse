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
	ipMAC := map[string]string{}
	conflict := map[string]bool{}
	for _, k := range keys {
		var d discovery.Result
		if e = s.Document(ctx, "discovery_totals", k, &d); e != nil {
			return e
		}
		for _, v := range d.Devices {
			v.Model = discovery.CleanDeviceName(v.Model)
			if v.IP != "" && v.MAC != "" {
				m := strings.ToLower(v.MAC)
				if prior := ipMAC[v.IP]; prior != "" && prior != m {
					conflict[v.IP] = true
				}
				ipMAC[v.IP] = m
			}
			if v.Model == "" && v.Serial == "" && v.HTTPPort == "" {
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
		h.Name = discovery.CleanDeviceName(h.Name)
		if h.Camera != nil {
			h.Camera.Model = discovery.CleanDeviceName(h.Camera.Model)
			continue
		}
		if h.CameraConflict || h.MAC == "" && conflict[h.Address] {
			continue
		}
		foundMAC, matched := byMAC[strings.ToLower(h.MAC)]
		x := foundMAC.device
		if !matched {
			x = byIP[h.Address].device
			if h.MAC != "" && x.MAC != "" && !strings.EqualFold(x.MAC, h.MAC) {
				continue
			}
		}
		for _, protocol := range x.Protocols {
			if protocol == "SADP" || protocol == "DHIP" {
				if x.IP == h.Address {
					h.Camera = &x
				}
				break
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
	h.Name = discovery.CleanDeviceName(h.Name)
	if h.Camera != nil {
		h.Camera.Model = discovery.CleanDeviceName(h.Camera.Model)
	}
	if h.Kind == "类型待核实" {
		h.Kind = ""
	}
	h.Discovery = strings.ReplaceAll(h.Discovery, "有可达证据", "在线")
	h.Discovery = strings.ReplaceAll(h.Discovery, "待核实", "无响应")
}
