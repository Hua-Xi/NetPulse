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
	"netpulse.mobile/internal/discovery"
	"netpulse.mobile/internal/network"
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
	w := watchdiag.Work{Scope: prefix, Gateway: nic.Gateway}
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
	if err = s.watchDiag.Start(q, w); err != nil {
		return nil, err
	}
	return s.watchDiag.Status(), nil
}
