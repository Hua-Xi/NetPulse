// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"sort"
	"strings"
	"time"

	"netpulse/internal/cctvprov"
	"netpulse/internal/discovery"
	"netpulse/internal/envcheck"
	"netpulse/internal/nvr"
	"netpulse/internal/packetdiag"
	"netpulse/internal/ping"
	"netpulse/internal/vault"
	"netpulse/internal/watchdiag"
)

func (a *App) WatchDiagStatus() watchdiag.Status { return a.watchDiag.Status() }
func (a *App) WatchDiagStop()                    { a.watchDiag.Stop() }

func (a *App) WatchDiagStart(q watchdiag.Input) error {
	adapters, err := discovery.Adapters()
	if err != nil {
		return err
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
		return errors.New("请选择现场网卡的局域网 IPv4")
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
			rows = append(rows, watchdiag.Device{IP: d.IP, Vendor: d.Vendor, Kind: d.Kind, Name: d.Model, Model: d.Model, Serial: d.Serial, URL: url, MAC: d.MAC})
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
	slot := vault.Slot{Namespace: "cctv", Name: "watchdiag-" + a.CurrentProject()}
	if len(q.Targets) == 0 && q.User == "" && q.Password == "" && a.store != nil {
		raw, e := slot.Get(a.ctx, a.store)
		if e != nil {
			return e
		}
		if len(raw) > 0 {
			var cr cctvprov.Credentials
			if json.Unmarshal(raw, &cr) == nil {
				q.User, q.Password = cr.User, cr.Password
			}
		}
	}
	if err = a.watchDiag.Start(q, w); err != nil {
		return err
	}
	if q.Remember && len(q.Targets) == 0 && a.store != nil {
		raw, e := json.Marshal(cctvprov.Credentials{User: q.User, Password: q.Password})
		if e == nil {
			e = slot.Put(a.ctx, a.store, raw)
		}
		if e != nil {
			return errors.New("诊断已启动，保存凭据失败")
		}
	}
	return nil
}

func (a *App) WatchDiagExport(text string) (string, error) {
	if len(text) == 0 || len(text) > 256<<10 {
		return "", errors.New("诊断单为空或过长")
	}
	return a.saveText("NetPulse-监控诊断单.txt", text)
}
