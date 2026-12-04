// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"strings"
	"time"

	"netpulse.mobile/internal/discovery"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

type occupancyEvidence struct {
	IP          string   `json:"ip"`
	Adapter     string   `json:"adapter"`
	At          string   `json:"at"`
	State       string   `json:"state"`
	Current     []string `json:"current"`
	Neighbor    string   `json:"neighbor"`
	History     string   `json:"history"`
	Reservation string   `json:"reservation"`
	Detail      string   `json:"detail"`
}

func occupancyRecords(p site.Package, networkKey string, target string) (string, string) {
	var newest time.Time
	history, reservation := "", ""
	record := func(stamp, label string) {
		at := site.ObservationTime(stamp)
		if history == "" || at.After(newest) {
			history = label
			if stamp != "" {
				history += " · " + stamp
			}
			newest = at
		}
	}
	if networkKey != "" {
		for _, scan := range p.Scans {
			if scan.NetworkKey != networkKey {
				continue
			}
			for _, d := range scan.Devices {
				if d.IP == target && (d.State == "online" || d.State == "up" || d.State == "neighbor") {
					record(scan.Time, "历史扫描 "+d.MAC+" "+d.Name)
				}
			}
		}
		for _, a := range p.Assets {
			if a.NetworkKey == networkKey && a.Device.IP == target {
				record(a.Seen, "现场资产 "+a.Device.MAC+" "+a.Name)
			}
		}
	}
	for _, r := range p.Reservations {
		if r.IP == target && (r.Reserved || r.Note != "") {
			reservation = "地址备注"
			if r.Reserved {
				reservation = "已预留"
			}
			if r.Note != "" {
				reservation += " · " + r.Note
			}
			break
		}
	}
	return strings.TrimSpace(history), reservation
}

func occupancyState(e occupancyEvidence, complete, neighborFound bool) string {
	if len(e.Current) > 0 {
		return "observed"
	}
	if !complete {
		return "incomplete"
	}
	if e.History != "" || e.Reservation != "" || neighborFound {
		return "recorded"
	}
	return "quiet"
}

// Source binding alone cannot select a route when two interfaces reach the same subnet.
func ambiguousProbeRoute(links network.Links, link network.Interface, target netip.Addr) bool {
	for _, other := range links.Interfaces {
		a, err := netip.ParseAddr(other.IP)
		if err == nil && a.Is4() && other.Name != link.Name && other.Prefix > 0 && netip.PrefixFrom(a, other.Prefix).Contains(target) {
			return true
		}
	}
	return false
}

func (s *Server) probePinnedAddress(ctx context.Context, host string, port int, adapter, local, networkID string) (network.ProbeResult, error) {
	ip, err := netip.ParseAddr(networkinput.Normalize(host))
	if err != nil || !ip.Is4() || !ip.IsValid() || !(ip.IsGlobalUnicast() || ip.IsLinkLocalUnicast()) || port < 0 || port > 65535 || adapter == "" || local == "" {
		return network.ProbeResult{}, errors.New("固定设备的网卡、地址或端口无效")
	}
	links := s.net.Links()
	link, err := surveyLink(links, "scan", adapter, local)
	if err != nil || link.NetworkID != networkID || ambiguousProbeRoute(links, link, ip) {
		return network.ProbeResult{}, errors.New("网卡已切换或存在相同目标路由，请核对后探测")
	}
	res := network.ProbeIPv4OnLink(ctx, ip, link, port)
	after, err := surveyLink(s.net.Links(), "scan", adapter, local)
	if err != nil || after.NetworkID != link.NetworkID || after.Gateway != link.Gateway || after.Prefix != link.Prefix {
		return network.ProbeResult{}, errors.New("探测期间网络已切换")
	}
	return res, nil
}

func (s *Server) checkOccupancy(ctx context.Context, r *http.Request) (occupancyEvidence, error) {
	var v struct{ Target, IP, Adapter, NetworkID, Site string }
	var e occupancyEvidence
	if err := parse(r, &v); err != nil {
		return e, err
	}
	v.Target = networkinput.Normalize(v.Target)
	ip, err := netip.ParseAddr(v.Target)
	if err != nil || !ip.Is4() || ip.IsUnspecified() || ip.IsLoopback() || ip.IsMulticast() || ip.String() == "255.255.255.255" {
		return e, errors.New("请输入单个有效的现场 IPv4 地址")
	}
	p, generation := s.store.Snapshot()
	siteID := p.Project.ID
	if siteID == "" {
		siteID = "legacy." + p.Project.Name
	}
	if v.Site != siteID {
		return e, errors.New("现场已切换，请重新选择地址")
	}
	links := s.net.Links()
	if v.Adapter == "" || v.IP == "" {
		return e, errors.New("请先选择现场网卡")
	}
	link, err := surveyLink(links, "discover", v.Adapter, v.IP)
	if err != nil || link.NetworkID != v.NetworkID {
		return e, errors.New("网卡或网络已变化，请重新选择后检测")
	}
	if _, err = surveyLink(links, "scan", link.Name, link.IP); err != nil {
		return e, err
	}
	source, _ := netip.ParseAddr(link.IP)
	scope := netip.PrefixFrom(source, link.Prefix)
	if link.Prefix <= 0 || !scope.IsValid() || !scope.Contains(ip) {
		return e, errors.New("目标地址超出所选网卡的 IPv4 网段")
	}
	if link.Prefix < 31 {
		b, base := ip.As4(), scope.Masked().Addr().As4()
		mask := net.CIDRMask(link.Prefix, 32)
		broadcast := true
		for i := range b {
			if b[i] != base[i]|^mask[i] {
				broadcast = false
				break
			}
		}
		if b == base || broadcast {
			return e, errors.New("网络地址或广播地址不能分配给设备")
		}
	}
	e = occupancyEvidence{IP: v.Target, Adapter: link.Name, Current: []string{}, State: "incomplete"}
	key := surveyNetworkKey(links, link)
	e.History, e.Reservation = occupancyRecords(p, key, v.Target)
	ctx, stop := context.WithTimeout(ctx, 8*time.Second)
	defer stop()
	probe := make(chan network.ProbeResult, 1)
	go func() {
		if ambiguousProbeRoute(links, link, ip) {
			probe <- network.ProbeResult{Unavailable: true, Detail: "多张网卡可达同一网段，请断开重叠链路后复测 ICMP / TCP"}
			return
		}
		probe <- network.ProbeIPv4OnLink(ctx, ip, link, 0)
	}()
	report, discoverErr := discovery.RunOnInterface(ctx, link.IP, &net.Interface{Name: link.Name, Index: link.Index})
	res := <-probe
	if source == ip {
		e.Current = append(e.Current, "所选网卡的本机地址")
	}
	if res.Online {
		e.Current = append(e.Current, res.Method+" · "+res.Detail)
	}
	for _, d := range report.Devices {
		if d.IP == v.Target && d.State == "online" {
			e.Current = append(e.Current, d.Method+" 应答 · "+d.MAC+" "+d.Name)
		}
	}
	neighbors, arpErr := network.ReadARPNeighbors()
	neighborFound := false
	for _, n := range neighbors {
		if n.IP == v.Target && n.Interface == link.Name {
			e.Neighbor = n.MAC + "（缓存，记录时间未获取）"
			neighborFound = true
			break
		}
	}
	if !neighborFound {
		if arpErr != nil {
			e.Neighbor = "未获取"
		} else {
			e.Neighbor = "未找到该地址"
		}
	}
	current, err := surveyLink(s.net.Links(), "discover", link.Name, link.IP)
	_, now := s.store.Snapshot()
	if err != nil || now != generation || current.Index != link.Index || current.NetworkID != link.NetworkID || current.Prefix != link.Prefix || current.Gateway != link.Gateway {
		return occupancyEvidence{}, errors.New("检测期间网卡或现场已切换，请在当前网络重新检测")
	}
	complete := ctx.Err() == nil && !res.Unavailable && discoverErr == nil && len(report.Warnings) == 0
	e.State = occupancyState(e, complete, neighborFound)
	if key == "" {
		e.History = "未获取（系统未提供网络标识）"
	}
	e.At = time.Now().Format(time.RFC3339)
	var details []string
	if res.Unavailable {
		details = append(details, res.Detail)
	}
	if ctx.Err() != nil {
		details = append(details, "探测被中断或超时")
	}
	if discoverErr != nil {
		details = append(details, "发现未完成")
	}
	details = append(details, report.Warnings...)
	e.Detail = strings.Join(details, " / ")
	return e, nil
}
