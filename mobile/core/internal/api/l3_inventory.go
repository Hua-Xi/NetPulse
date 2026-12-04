package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/networkinput"
	"netpulse.mobile/internal/site"
	"sort"
	"strings"
	"time"
)

func (s *Server) handleL3(r *http.Request, op string) (any, error) {
	switch op {
	case "status":
		return s.l3.Status(), nil
	case "stop":
		s.l3.Stop()
		return true, nil
	case "candidates":
		seen := map[string]bool{}
		for _, nic := range s.net.Links().Interfaces {
			add := func(raw string, bits int) {
				a, e := netip.ParseAddr(raw)
				if e == nil && a.Is4() && a.IsPrivate() && bits >= 22 && bits <= 32 {
					seen[netip.PrefixFrom(a, bits).Masked().String()] = true
				}
			}
			for _, r := range nic.Routes {
				if p, e := netip.ParsePrefix(r); e == nil {
					add(p.Addr().String(), p.Bits())
				}
			}
			add(nic.IP, nic.Prefix)
			add(nic.Gateway, 24)
			add(nic.DHCPServer, 24)
			for _, raw := range nic.DNS {
				add(raw, 24)
			}
		}
		var out []string
		for p := range seen {
			out = append(out, p)
		}
		sort.Strings(out)
		return out, nil
	case "start":
		var c l3inventory.Config
		if e := parse(r, &c); e != nil {
			return nil, e
		}
		c.Scope = networkinput.Normalize(c.Scope)
		c.Switch = networkinput.Normalize(c.Switch)
		c.Source = networkinput.Normalize(c.Source)
		project, gen := s.store.Snapshot()
		links := s.net.Links()
		key := topologyScope(links)
		if c.Source != "" {
			found := false
			for _, i := range links.Interfaces {
				if c.Source == i.IP {
					found = true
					break
				}
			}
			if !found {
				return nil, errors.New("所选网卡已变化")
			}
		}
		selectedKey := key
		if c.Source != "" {
			for _, link := range links.Interfaces {
				if link.IP == c.Source {
					selectedKey = surveyNetworkKey(links, link)
					break
				}
			}
		}
		latest := map[string]bool{}
		for i := len(project.Scans) - 1; i >= 0; i-- {
			scan := project.Scans[i]
			at := site.ObservationTime(scan.Time)
			if selectedKey == "" || scan.NetworkKey != selectedKey || (c.Source != "" && scan.LocalIP != c.Source) ||
				time.Since(at) < 0 || time.Since(at) > 10*time.Minute {
				continue
			}
			mode := ""
			for _, prefix := range []string{"设备发现", "网段扫描"} {
				if strings.HasPrefix(scan.Source, prefix) {
					mode = prefix
					break
				}
			}
			if mode == "" || latest[mode] {
				continue
			}
			latest[mode] = true
			for _, row := range scan.Devices {
				if row.IP == "" || !row.SeenOnline() {
					continue
				}
				var evidence []string
				d := l3inventory.Device{IP: row.IP, LinkIPv6: row.LinkIPv6, Port: row.LinkPort, MAC: row.MAC, Name: row.Name, Model: row.Model, Serial: row.Serial, Vendor: row.Vendor, Kind: row.Kind}
				for _, tag := range strings.Split(row.Source, " / ") {
					if tag == "未激活设备" {
						d.Activation = "false"
					} else if tag != "" {
						evidence = append(evidence, tag)
					}
				}
				if mode == "网段扫描" && len(evidence) == 0 {
					continue
				}
				if len(evidence) == 0 {
					evidence = []string{"二层发现"}
				}
				d.Evidence = evidence
				c.LinkRows = append(c.LinkRows, d)
			}
			if len(latest) == 2 {
				break
			}
		}
		e := s.l3.Start(context.Background(), c, 32, func(ctx context.Context, status l3inventory.Status) (string, error) {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if topologyScope(s.net.Links()) != key {
				return "", errors.New("网络已变化，未合并至现场清单")
			}
			id, e := fabricID()
			if e != nil {
				return "", e
			}
			scan := site.Scan{ID: id, Time: status.Started, Source: "三层跨网段透视", NetworkKey: selectedKey, Scope: c.Scope, LocalIP: c.Source}
			for _, row := range status.Devices {
				state := "neighbor"
				if row.RTT > 0 {
					state = "up"
				}
				d := site.Device{Source: strings.Join(append(append([]string{}, row.Evidence...), row.Badges...), " / "), IP: row.IP, LinkIPv6: row.LinkIPv6, LinkPort: row.Port, MAC: row.MAC, Kind: row.Kind, Name: row.Name, Model: row.Model, Serial: row.Serial, Vendor: row.Vendor, State: state}
				for _, p := range row.Open {
					d.Ports = append(d.Ports, site.Port{Protocol: "tcp", State: "open", Number: p})
				}
				scan.Devices = append(scan.Devices, d)
			}
			return id, s.store.ObserveScan(gen, scan.Devices, &scan)
		})
		return true, e
	default:
		return nil, errors.New("未知三层盘点操作 " + strings.TrimSpace(op))
	}
}
