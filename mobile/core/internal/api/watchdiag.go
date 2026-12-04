// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvguard"
	"netpulse.mobile/internal/cctvrtsp"
	"netpulse.mobile/internal/discovery"
	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/packetdiag"
	"netpulse.mobile/internal/rootprobe"
	"netpulse.mobile/internal/watchdiag"
)

func (s *Server) watchDiagRequest(r *http.Request, action string) (any, error) {
	switch action {
	case "status":
		return s.watchDiag.Status(), nil
	case "stop":
		s.watchDiag.Stop()
		return s.watchDiag.Status(), nil
	case "start", "discover":
	default:
		return nil, errors.New("未知整网诊断操作")
	}
	var q watchdiag.Input
	if err := parse(r, &q); err != nil {
		return nil, err
	}
	var nic network.Interface
	for _, link := range s.net.Links().Interfaces {
		if link.IP == q.Source && (q.Adapter == 0 || link.Index == q.Adapter) && watchdiag.PrivateIP(link.IP) {
			nic = link
			break
		}
	}
	ip, err := netip.ParseAddr(nic.IP)
	if err != nil {
		return nil, errors.New("请选中连接监控网的 IPv4 网卡")
	}
	prefix := netip.PrefixFrom(ip, nic.Prefix)
	project, _ := s.store.Snapshot()
	w := watchdiag.Work{Scope: prefix, Gateway: nic.Gateway, Site: project.Project.ID}
	w.Discover = func(ctx context.Context) ([]watchdiag.Device, error) {
		iface, _ := net.InterfaceByName(nic.Name)
		r, e := discovery.RunOnInterface(ctx, nic.IP, iface)
		devices := []watchdiag.Device{}
		for _, d := range r.Devices {
			devices = append(devices, watchdiag.Device{IP: d.IP, Vendor: d.Vendor, Kind: d.Kind, Model: d.Model, Serial: d.Serial, URL: d.ManagementURL, MAC: d.MAC, Conflict: d.IPConflict || d.IdentityAmbiguous})
		}
		return devices, e
	}
	if action == "discover" {
		if q.Cross {
			var passive func(context.Context) ([]packetdiag.RoutingHint, error)
			if s.root.Status() {
				passive = func(ctx context.Context) ([]packetdiag.RoutingHint, error) {
					raw, err := s.root.Call(ctx, rootprobe.Request{Action: "radar", Adapter: nic.Name, Source: nic.IP, Seconds: 3, HealthOnly: true})
					if err != nil {
						return nil, err
					}
					var report struct {
						Routing []packetdiag.RoutingHint `json:"routing"`
					}
					err = json.Unmarshal(raw, &report)
					return report.Routing, err
				}
			}
			w.Extend = func(ctx context.Context, q watchdiag.Input) (watchdiag.CrossResult, error) {
				return watchdiag.CrossSurvey(ctx, q, prefix, nic.Gateway, func(context.Context) watchdiag.CrossEvidence {
					hints := watchdiag.CrossEvidence{Routes: append(append([]string{nic.Gateway}, nic.Routes...), nic.DNS...)}
					peers, e := network.EstablishedTCPPeers()
					if e != nil {
						hints.Notice = "当前 Android 未开放本机活跃 TCP 连接表，可指定补充网段。"
					}
					for _, peer := range peers {
						hints.Peers = append(hints.Peers, l3inventory.Peer{Source: peer.Source, Address: peer.Address, Port: peer.Port})
					}
					return hints
				}, passive)
			}
		}
		return s.watchDiag.Discover(r.Context(), q, w)
	}
	if s.root.Status() {
		w.Passive = func(ctx context.Context) ([]string, error) {
			raw, e := s.root.Call(ctx, rootprobe.Request{Action: "radar", Adapter: nic.Name, Source: nic.IP, Seconds: 5, HealthOnly: true})
			if e != nil {
				return nil, e
			}
			var report struct {
				rootprobe.Report
				Findings []string `json:"findings"`
			}
			if err := json.Unmarshal(raw, &report); err != nil {
				return nil, err
			}
			results := report.Findings
			for _, alert := range report.Alerts {
				if strings.Contains(alert, "冲突") || strings.Contains(alert, "DHCP") {
					results = append(results, alert)
				}
			}
			return results, nil
		}
	}
	w.Echo = func(ctx context.Context, target string) watchdiag.Point {
		rtt, e := lanBenchEcho(ctx, nic.IP, target)
		var timeout net.Error
		missing := errors.Is(e, context.DeadlineExceeded) || (errors.As(e, &timeout) && timeout.Timeout())
		return watchdiag.Point{OK: e == nil, Unknown: e != nil && !missing, RTT: float64(rtt) / float64(time.Millisecond)}
	}
	w.Inspect = func(ctx context.Context, d watchdiag.Device, u, p string) watchdiag.Recorder {
		out := watchdiag.Recorder{IP: d.IP, Vendor: d.Vendor}
		address := "http://" + d.IP
		if v, e := url.Parse(d.URL); e == nil && v.Hostname() == d.IP && (v.Scheme == "http" || v.Scheme == "https") && v.User == nil {
			address = v.Scheme + "://" + v.Host
		}
		report, err := s.cameras.Inventory(ctx, cctv.Device{URL: address, Vendor: d.Vendor, User: u, Password: p})
		if err != nil {
			out.Error = err.Error()
			return out
		}
		out.Streams = report.StreamSummary
		for _, c := range report.Channels {
			if c.Status == "在线" {
				out.Online++
				out.OnlineChannels = append(out.OnlineChannels, c.ID)
			}
			if c.Status == "离线" {
				out.Offline++
			}
		}
		for _, disk := range report.Disks {
			switch strings.ToLower(disk.Status) {
			case "error", "fault", "abnormal", "unformatted", "uninitialized", "异常":
				out.DisksBad++
			}
		}
		if len(report.Channels)+len(report.Disks)+len(out.Streams.Streams) == 0 {
			out.Error = "未读到通道、码流或硬盘状态"
		}
		return out
	}
	w.Sample = func(ctx context.Context, d watchdiag.Device, channel, user, password string, seconds int) (float64, float64, error) {
		target, err := watchdiag.StreamURL(d, channel)
		if err != nil {
			return 0, 0, err
		}
		result, err := cctvrtsp.Probe(ctx, cctvrtsp.Request{URL: target, Username: user, Password: password, Seconds: seconds})
		if cctvguard.Blocked(d.IP) {
			return 0, 0, watchdiag.ErrSampleDenied
		}
		return result.Kbps, result.FPS, err
	}
	if len(q.Targets) == 0 {
		key := surveyNetworkKey(s.net.Links(), nic)
		w.History = func(context.Context) []watchdiag.Sight {
			var history []watchdiag.Sight
			if key == "" {
				return nil
			}
			for i := len(project.Scans) - 1; i >= max(0, len(project.Scans)-16); i-- {
				scan := project.Scans[i]
				if !scan.Complete || scan.NetworkKey != key || scan.Adapter != nic.Name || scan.LocalIP != nic.IP {
					continue
				}
				for _, d := range scan.Devices {
					if d.State != "online" && d.State != "up" && d.State != "在线" {
						continue
					}
					row := watchdiag.ObservedDevice{IP: d.IP, Kind: d.Kind, Model: d.Model, Serial: d.Serial, MAC: d.MAC, Vendor: d.Vendor}
					for _, port := range d.Ports {
						if port.State == "open" {
							row.Open = append(row.Open, port.Number)
						}
					}
					history = append(history, watchdiag.Sight{At: scan.Time, Device: row})
				}
			}
			return history
		}
	}
	if err = s.watchDiag.Start(q, w); err != nil {
		return nil, err
	}
	return s.watchDiag.Status(), nil
}
