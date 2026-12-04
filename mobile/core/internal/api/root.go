package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/site"
	"strconv"
	"time"

	"netpulse.mobile/internal/rootprobe"
)

func (s *Server) rootStatus() map[string]bool {
	return map[string]bool{"enabled": s.root.Status(), "available": rootprobe.Available()}
}

func (s *Server) handleRoot(r *http.Request, path string) (any, error) {
	switch path {
	case "root/status":
		return s.rootStatus(), nil
	case "root/toggle":
		var q struct{ Enabled bool }
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if q.Enabled {
			if err := s.root.Enable(r.Context()); err != nil {
				return nil, err
			}
		} else {
			if s.root.Status() && !s.capture.snapshot().Running {
				if _, err := s.root.Call(r.Context(), rootprobe.Request{Action: "clear_aliases"}); err != nil && !errors.Is(err, rootprobe.ErrBusy) {
					return nil, err
				}
			}
			s.capture.clear()
			s.captureFile.close()
			s.root.Close()
		}
		return s.rootStatus(), nil
	case "root/aliases":
		var q struct{ Action, NIC, TargetIP, CIDR string }
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		switch q.Action {
		case "list_aliases", "add_alias", "del_alias", "clear_aliases":
			return s.root.Call(r.Context(), rootprobe.Request{Action: q.Action, NIC: q.NIC, TargetIP: networkinput.Normalize(q.TargetIP), CIDR: networkinput.Normalize(q.CIDR)})
		default:
			return nil, errors.New("未知临时辅助地址操作")
		}
	case "root/capture-status":
		v := s.capture.snapshot()
		rev, _ := strconv.ParseUint(r.URL.Query().Get("revision"), 10, 64)
		after, _ := strconv.Atoi(r.URL.Query().Get("after"))
		if rev != v.Revision {
			after = 0
		}
		v.Result = s.captureFile.view(v.Revision, after)
		return v, nil
	case "root/capture-result":
		return s.capture.snapshot(), nil
	case "root/capture-file":
		var query struct{ Revision uint64 }
		if err := parse(r, &query); err != nil {
			return nil, err
		}
		state := s.capture.snapshot()
		if state.Running || state.Revision != query.Revision {
			return nil, errors.New("请等待当前抓包完成并核对申请轮次")
		}
		return s.captureFile.data(query.Revision)
	case "root/capture-diagnose":
		var q struct{ Revision uint64 }
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		report, _ := s.captureFile.report(q.Revision)
		if report == nil {
			return nil, errors.New("这次采集还没有可提炼的报文")
		}
		return report, nil
	case "root/capture-ledger":
		var q struct {
			Revision            uint64
			MAC, Port, Protocol string
		}
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		report, gen := s.captureFile.report(q.Revision)
		if report == nil {
			return nil, errors.New("这条链路观测已更新，请重新选择")
		}
		for _, n := range report.Neighbors {
			if n.MAC != q.MAC || n.Port != q.Port || n.Protocol != q.Protocol {
				continue
			}
			addr, e := netip.ParseAddr(n.Management)
			if e != nil || !addr.Is4() {
				return nil, errors.New("该交换机未广播 IPv4 管理地址，可先复制端口信息")
			}
			note := fmt.Sprintf("%s · %s", n.Protocol, n.Port)
			if n.VLAN > 0 {
				note += fmt.Sprintf(" · VLAN %d", n.VLAN)
			}
			key := topologyScope(s.net.Links())
			return true, s.store.UpdateAtGeneration(gen, func(p *site.Package) error {
				for i, row := range p.Assets {
					if row.NetworkKey == key && row.Device.MAC == n.MAC && row.Device.IP == addr.String() {
						p.Assets[i].Device.LinkPort = note
						if row.Area == "" {
							p.Assets[i].Area = note
						} else if row.Area != note && row.Tags == "" {
							p.Assets[i].Tags = note
						}
						return nil
					}
				}
				p.Assets = append(p.Assets, site.Asset{NetworkKey: key, Name: n.Name, Area: note, Seen: time.Now().UTC().Format(time.RFC3339Nano), Device: site.Device{IP: addr.String(), MAC: n.MAC, Name: n.Name, Vendor: n.Model, LinkPort: note, Kind: "交换机", Source: n.Protocol, State: "neighbor"}})
				return nil
			})
		}
		return nil, errors.New("这条链路观测已更新，请重新选择")
	case "root/capture-start":
		var q rootprobe.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if !q.Capture || (q.Action != "radar" && q.Action != "l2scan") {
			return nil, errors.New("请选择抓包任务")
		}
		if !s.root.Status() {
			return nil, errors.New("插线静听与抓包需要 Root；普通设备发现无需 Root")
		}
		var prefix netip.Prefix
		for _, link := range s.net.Links().Interfaces {
			if link.Name == q.Adapter && link.IP == q.Source {
				if ip, err := netip.ParseAddr(link.IP); err == nil {
					prefix = netip.PrefixFrom(ip, link.Prefix)
				}
				break
			}
		}
		_, gen := s.store.Snapshot()
		timeout := 2 * time.Minute
		if q.Continuous {
			timeout = 0
		}
		return s.capture.start(q.Adapter, timeout, func(ctx context.Context, _ func(any)) (any, error) {
			if e := s.captureFile.beginWithScope(s.store.Directory(), s.capture.snapshot().Revision, gen, prefix); e != nil {
				return nil, e
			}
			defer s.captureFile.finish()
			return s.root.Capture(ctx, q, s.captureFile.appendBlock)
		})
	case "root/run":
		var q rootprobe.Request
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		return s.root.Call(r.Context(), q)
	}
	return nil, errors.New("未知 Root 操作")
}
