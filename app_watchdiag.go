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

func (a *App) WatchDiagDiscover(q watchdiag.Input) (watchdiag.Survey, error) {
	w, err := watchDiagWork(q)
	if err != nil {
		return watchdiag.Survey{}, err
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
	return w, nil
}

func (a *App) WatchDiagExport(text string) (string, error) {
	if len(text) == 0 || len(text) > 256<<10 {
		return "", errors.New("诊断单为空或过长")
	}
	return a.saveText("NetPulse-监控诊断单.txt", text)
}
