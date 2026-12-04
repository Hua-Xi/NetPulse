package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/netip"
	"netpulse/internal/discovery"
	"netpulse/internal/l3inventory"
	"netpulse/internal/scanner"
	"sort"
	"strings"
	"time"
)

func (a *App) L3InventoryStatus() l3inventory.Status { return a.l3.Status() }
func (a *App) StopL3Inventory()                      { a.l3.Stop() }
func (a *App) L3InventoryCandidates() ([]string, error) {
	inv, e := a.NetcardInventory()
	if e != nil {
		return nil, e
	}
	found := map[string]bool{}
	add := func(raw string) {
		p, e := netip.ParsePrefix(raw)
		if e != nil {
			ip, e := netip.ParseAddr(raw)
			if e != nil {
				return
			}
			p = netip.PrefixFrom(ip, 24)
		}
		if p.IsValid() && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() >= 22 {
			found[p.Masked().String()] = true
		}
	}
	for _, nic := range inv.Adapters {
		for _, ip := range nic.Addresses {
			if a, e := netip.ParseAddr(ip.IP); e == nil && a.Is4() {
				add(netip.PrefixFrom(a, ip.Prefix).String())
			}
		}
		for _, g := range nic.Gateways {
			add(g.NextHop)
		}
		for _, dns := range nic.DNS {
			add(dns)
		}
	}
	for _, route := range inv.Routes {
		add(route.Destination)
	}
	var out []string
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
func (a *App) StartL3Inventory(config l3inventory.Config) error {
	last := a.DiscoveryLast()
	if at, err := time.Parse(time.RFC3339Nano, last.At); err == nil && time.Since(at) >= 0 && time.Since(at) <= 10*time.Minute {
		matches := config.Source == ""
		if adapters, err := discovery.Adapters(); err == nil && config.Source != "" {
			for _, nic := range adapters {
				if nic.Index != last.Index {
					continue
				}
				for _, raw := range nic.Prefixes {
					if p, e := netip.ParsePrefix(raw); e == nil && p.Addr().String() == config.Source {
						matches = true
					}
				}
			}
		}
		if matches {
			rows := last.CurrentDevices
			if rows == nil && last.Rounds <= 1 {
				rows = last.Devices
			}
			for _, row := range rows {
				if row.IP != "" {
					config.LinkRows = append(config.LinkRows, l3inventory.Device{IP: row.IP, LinkIPv6: row.LinkIPv6, MAC: row.MAC, Name: row.Model, Model: row.Model, Serial: row.Serial, Vendor: row.Vendor, Kind: row.Kind, Activation: row.Activation, Evidence: row.Protocols, Port: row.Port})
				}
			}
		}
	}
	return a.l3.Start(a.ctx, config, 64, func(ctx context.Context, s l3inventory.Status) (string, error) {
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			return "", err
		}
		report := scanner.Report{ID: hex.EncodeToString(id[:]), Time: s.Started, Source: "三层跨网段透视", Scope: config.Scope}
		for _, d := range s.Devices {
			state := "neighbor"
			if d.RTT > 0 {
				state = "up"
			}
			h := scanner.Host{OS: d.Summary(), Address: d.IP, MAC: d.MAC, Name: d.Name, Model: d.Model, Serial: d.Serial, Vendor: d.Vendor, Kind: d.Kind, Discovery: strings.Join(d.Evidence, " / "), State: state}
			for _, tag := range d.Evidence {
				h.Evidence = append(h.Evidence, scanner.Evidence{ID: tag, Output: strings.TrimSpace(d.Segment + " " + d.Interface + " " + d.Port)})
			}
			for _, p := range d.Open {
				h.Services = append(h.Services, scanner.Service{Port: p, Protocol: "tcp", State: "open", Reason: "connect"})
			}
			report.Hosts = append(report.Hosts, h)
		}
		if e := a.store.MergeNames(ctx, &report); e != nil {
			return "", e
		}
		if _, e := a.graphUpdate(ctx, report, discovery.Result{}, false); e != nil {
			return "", e
		}
		return report.ID, a.store.SaveInventoryScan(ctx, report)
	})
}
