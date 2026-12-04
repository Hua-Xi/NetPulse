// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"netpulse/internal/cctv"
	"netpulse/internal/cctvprov"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/l3inventory"
	"netpulse/internal/nvr"
	"netpulse/internal/packetdiag"
	"netpulse/internal/ping"
	"netpulse/internal/toolbox"
	"netpulse/internal/vault"
	"netpulse/internal/watchdiag"
)

func (a *App) WatchDiagStatus() watchdiag.Status { return a.watchDiag.Status() }
func (a *App) WatchDiagStop()                    { a.watchDiag.Stop() }

func (a *App) WatchDiagDiscover(q watchdiag.Input) (watchdiag.Survey, error) {
	w, err := watchDiagWork(q)
	if err != nil {
		return watchdiag.Survey{}, err
	}
	w.Site = a.CurrentProject()
	if q.Cross {
		var passive func(context.Context) ([]packetdiag.RoutingHint, error)
		if discovery.PassiveAvailable() {
			passive = func(ctx context.Context) ([]packetdiag.RoutingHint, error) {
				an := packetdiag.New([]netip.Prefix{w.Scope.Masked()}, nil)
				err := discovery.CapturePackets(ctx, q.Adapter, func(frame []byte, _ int, at time.Time) { an.Observe(frame, at) })
				if errors.Is(err, context.DeadlineExceeded) {
					err = nil
				}
				return an.Report(time.Now()).Routing, err
			}
		}
		w.Extend = func(ctx context.Context, input watchdiag.Input) (watchdiag.CrossResult, error) {
			return watchdiag.CrossSurvey(ctx, input, w.Scope, w.Gateway, func(ctx context.Context) watchdiag.CrossEvidence {
				hints := watchdiag.CrossEvidence{Routes: []string{w.Gateway}}
				if peers, e := toolbox.ActiveSockets(ctx); e == nil {
					for _, peer := range peers {
						hints.Peers = append(hints.Peers, l3inventory.Peer{Source: peer.PortInfo.Address, Address: peer.Remote, Port: peer.RemotePort})
					}
				} else {
					hints.Notice = "本机活跃 TCP 连接表不可用。"
				}
				phase, cancel := context.WithTimeout(ctx, 3*time.Second)
				defer cancel()
				if a.netcard != nil {
					if inv, e := a.netcard.Inspect(phase); e == nil {
						for _, route := range inv.Routes {
							if route.Index == q.Adapter {
								hints.Routes = append(hints.Routes, route.Destination)
							}
						}
						for _, nic := range inv.Adapters {
							if nic.Index == q.Adapter {
								hints.Routes = append(hints.Routes, nic.DNS...)
							}
						}
					}
				}
				return hints
			}, passive)
		}
	}
	survey, err := a.watchDiag.Discover(a.ctx, q, w)
	if err != nil {
		return survey, err
	}
	project := a.CurrentProject()
	for i := range survey.Recorders {
		d := &survey.Recorders[i]
		d.Saved = a.watchDiagSaved(project, d.IP, d.Vendor)
	}
	return survey, nil
}

func watchDiagSlot(project, ip, vendor string) vault.Slot {
	key := sha256.Sum256([]byte(project + "\x00" + ip + "\x00" + vendor))
	return vault.Slot{Namespace: "cctv", Name: fmt.Sprintf("watchdiag-nvr-%x", key)}
}

func (a *App) watchDiagSaved(project, ip, vendor string) bool {
	if a.store == nil || !watchdiag.PrivateIP(ip) || (vendor != "hikvision" && vendor != "dahua") {
		return false
	}
	raw, err := watchDiagSlot(project, ip, vendor).Cipher(a.ctx, a.store)
	return err == nil && len(raw) > 0
}

func (a *App) WatchDiagSaved(ip, vendor string) bool {
	return a.watchDiagSaved(a.CurrentProject(), ip, vendor)
}

func (a *App) WatchDiagStart(q watchdiag.Input) error {
	w, err := watchDiagWork(q)
	if err != nil {
		return err
	}
	w.Site = a.CurrentProject()
	if len(q.Targets) == 0 && a.store != nil {
		project := a.CurrentProject()
		w.Load = func(d watchdiag.Device) (string, string, error) {
			raw, err := watchDiagSlot(project, d.IP, d.Vendor).Get(a.ctx, a.store)
			if err != nil || len(raw) == 0 {
				return "", "", err
			}
			var cr cctvprov.Credentials
			err = json.Unmarshal(raw, &cr)
			return cr.User, cr.Password, err
		}
		w.Save = func(d watchdiag.Device, user, password string) error {
			data, err := json.Marshal(cctvprov.Credentials{User: user, Password: password})
			if err != nil {
				return err
			}
			return watchDiagSlot(project, d.IP, d.Vendor).Put(a.ctx, a.store, data)
		}
	} else if q.Remember {
		return errors.New("本机加密凭据存储不可用，请取消勾选后重试")
	}
	if len(q.Targets) == 0 && a.store != nil {
		w.History = func(ctx context.Context) []watchdiag.Sight {
			records, _ := a.store.RecentScans(ctx, 10)
			var history []watchdiag.Sight
			var adapterScope string
			interfaces, _ := discovery.Adapters()
			for _, nic := range interfaces {
				if nic.Index == q.Adapter {
					adapterScope = discovery.AdapterScope(nic)
					break
				}
			}
			for _, item := range records {
				report, err := a.store.Scan(ctx, item.ID)
				if err != nil || adapterScope == "" || report.ArrivalScope != fmt.Sprintf("go-%x", sha256.Sum256([]byte(report.Scope+"/"+adapterScope))) {
					continue
				}
				for _, h := range report.Hosts {
					if h.State != "up" || h.CameraConflict {
						continue
					}
					history = append(history, watchdiag.Sight{At: report.Time, Device: watchdiag.ObservedDevice{IP: h.Address, Kind: h.Kind, Model: h.Model, Serial: h.Serial, MAC: h.MAC, Vendor: h.Vendor}})
				}
			}
			return history
		}
	}
	return a.watchDiag.Start(q, w)
}

func watchDiagWork(q watchdiag.Input) (watchdiag.Work, error) {
	adapters, err := discovery.Adapters()
	if err != nil {
		return watchdiag.Work{}, err
	}
	var prefix netip.Prefix
	for _, nic := range adapters {
		if q.Adapter != nic.Index {
			continue
		}
		for _, raw := range nic.Prefixes {
			p, e := netip.ParsePrefix(raw)
			if e == nil && (q.Source == "" || p.Addr().String() == q.Source) && watchdiag.PrivateIP(p.Addr().String()) {
				prefix = p
				break
			}
		}
	}
	if !prefix.IsValid() {
		return watchdiag.Work{}, errors.New("请选择现场网卡的局域网 IPv4")
	}
	from := prefix.Addr().String()
	gateways := []string{}
	for ip := range envcheck.Gateways(q.Adapter) {
		if watchdiag.PrivateIP(ip) {
			gateways = append(gateways, ip)
		}
	}
	sort.Strings(gateways)
	w := watchdiag.Work{Scope: prefix}
	if len(gateways) > 0 {
		w.Gateway = gateways[0]
	}
	w.Discover = func(ctx context.Context) ([]watchdiag.Device, error) {
		found, e := discovery.Run(ctx, discovery.Config{Index: q.Adapter, Seconds: 5, Rounds: 1})
		rows := []watchdiag.Device{}
		for _, d := range found.Devices {
			url := ""
			for _, candidate := range d.URLs {
				if strings.HasPrefix(candidate, "https://") || strings.HasPrefix(candidate, "http://") {
					if u, e := (cctvprov.Device{IP: d.IP, BaseURL: candidate}).Endpoint(); e == nil {
						url = u.String()
						break
					}
				}
			}
			rows = append(rows, watchdiag.Device{IP: d.IP, Vendor: d.Vendor, Kind: d.Kind, Model: d.Model, Serial: d.Serial, URL: url, MAC: d.MAC})
		}
		return rows, e
	}
	if discovery.PassiveAvailable() {
		w.Passive = func(ctx context.Context) ([]string, error) {
			an := packetdiag.New([]netip.Prefix{prefix.Masked()}, nil)
			e := discovery.CapturePackets(ctx, q.Adapter, func(b []byte, _ int, at time.Time) { an.Observe(b, at) })
			if e != nil && !errors.Is(e, context.DeadlineExceeded) {
				return nil, e
			}
			var findings []string
			for _, f := range an.Report(time.Now()).Findings {
				if f.Kind == "arp-conflict" || f.Kind == "dhcp-multiple" {
					findings = append(findings, strings.TrimSpace(f.Title+" "+f.Target))
				}
			}
			return findings, nil
		}
	}
	w.Inspect = func(ctx context.Context, d watchdiag.Device, u, p string) watchdiag.Recorder {
		out := watchdiag.Recorder{IP: d.IP, Vendor: d.Vendor}
		report, e := nvr.Read(ctx, cctvprov.Device{IP: d.IP, BaseURL: d.URL, Vendor: d.Vendor}, cctvprov.Credentials{User: u, Password: p})
		if e != nil {
			out.Error = e.Error()
			return out
		}
		out.Streams = report.StreamSummary
		for _, c := range report.Channels {
			if c.State == "在线" {
				out.Online++
				out.OnlineChannels = append(out.OnlineChannels, c.ID)
			}
			if c.State == "离线" {
				out.Offline++
			}
		}
		for _, disk := range report.Disks {
			if disk.State == "异常" || disk.State == "未格式化" {
				out.DisksBad++
			}
		}
		if len(report.Channels)+len(report.Disks)+len(out.Streams.Streams) == 0 {
			out.Error = "未读到通道、码流或硬盘状态"
		}
		return out
	}
	w.Echo = func(ctx context.Context, ip string) watchdiag.Point {
		sample := ping.Probe(ctx, ping.Config{Target: ip, Address: ip, Source: from, Protocol: "icmp", TimeoutMS: 400, Count: 1}, 1)
		return watchdiag.Point{OK: sample.Status == "success", Unknown: sample.Status != "success" && sample.Status != "timeout", RTT: sample.RTTMs}
	}
	w.Sample = func(ctx context.Context, d watchdiag.Device, channel, user, password string, seconds int) (float64, float64, error) {
		target, err := watchdiag.StreamURL(d, channel)
		if err != nil {
			return 0, 0, err
		}
		result, err := cctv.Audit(ctx, nil, cctv.Request{Targets: []string{target}, User: user, Password: password, Seconds: seconds, Transport: "tcp"})
		if cctvprov.Blocked(d.IP) {
			return 0, 0, watchdiag.ErrSampleDenied
		}
		if err != nil {
			return 0, 0, err
		}
		if len(result) != 1 || result[0].Issue != "" {
			return 0, 0, errors.New("未读到录像机 RTSP 视频样本")
		}
		return result[0].Metrics.Mbps * 1000, result[0].Metrics.FPS, nil
	}
	return w, nil
}

func (a *App) WatchDiagExport(text string) (string, error) {
	if len(text) == 0 || len(text) > 256<<10 {
		return "", errors.New("诊断单为空或过长")
	}
	return a.saveText("NetPulse-监控诊断单.txt", text)
}
