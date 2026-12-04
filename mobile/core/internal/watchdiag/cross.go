// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"netpulse.mobile/internal/l3inventory"
	"netpulse.mobile/internal/packetdiag"
	"netpulse.mobile/internal/snmpaudit"
)

type CrossEvidence struct {
	Routes []string
	Peers  []l3inventory.Peer
	Notice string
}
type CrossResult struct {
	Devices           []Device
	Candidates, Notes []string
}

func CrossSurvey(ctx context.Context, q Input, local netip.Prefix, gateway string, evidence func(context.Context) CrossEvidence, passive func(context.Context) ([]packetdiag.RoutingHint, error)) (CrossResult, error) {
	var read CrossEvidence
	var observations []packetdiag.RoutingHint
	var inventory snmpaudit.Inventory
	var passiveErr, snmpErr error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); read = evidence(ctx) }()
	if passive != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			timed, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			observations, passiveErr = passive(timed)
		}()
	}
	if q.SNMPCommunity != "" && PrivateIP(gateway) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			timed, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()
			inventory, snmpErr = snmpaudit.ReadInventory(timed, gateway, q.SNMPCommunity, false)
		}()
	}
	wg.Wait()
	peers := l3inventory.ActiveSurveillancePeers(local.Addr().String(), read.Peers)
	result := CrossResult{}
	if read.Notice != "" {
		result.Notes = append(result.Notes, read.Notice)
	}
	if passiveErr != nil {
		result.Notes = append(result.Notes, "未能读取被动路由组播线索。")
	}
	if q.SNMPCommunity != "" && !PrivateIP(gateway) {
		result.Notes = append(result.Notes, "所选网卡没有可用的私有 IPv4 网关，已跳过 SNMP。")
	}
	if snmpErr != nil {
		result.Notes = append(result.Notes, "网关未提供可读的 SNMP 路由或邻居数据。")
	}
	candidates := append(slices.Clone(read.Routes), inventory.Routes...)
	for _, hint := range observations {
		candidates = append(candidates, hint.Network, hint.VirtualIP, hint.Source)
	}
	neighbors := map[string]string{}
	for _, n := range inventory.Neighbors {
		if n.Network != "" {
			candidates = append(candidates, n.Network)
		}
		if old, ok := neighbors[n.IP]; !ok || old == n.MAC {
			neighbors[n.IP] = n.MAC
		} else {
			neighbors[n.IP] = ""
		}
	}
	for _, peer := range peers {
		candidates = append(candidates, peer.String())
	}
	result.Candidates = candidateNetworks(local, candidates)
	found, err := l3inventory.SurveySurveillance(ctx, local, q.ExtraScope, peers)
	if err != nil {
		return result, err
	}
	if len(found.Skipped) > 0 {
		result.Notes = append(result.Notes, "补充网段的候选网关未回应，已跳过 "+strings.Join(found.Skipped, "、")+"。可录入单台 NVR 地址。")
	}
	vendorPorts := map[string]string{}
	for _, peer := range read.Peers {
		if peer.Source != local.Addr().String() {
			continue
		}
		switch peer.Port {
		case 8000:
			vendorPorts[peer.Address] = "hikvision"
		case 37777:
			vendorPorts[peer.Address] = "dahua"
		}
	}
	for _, d := range found.Devices {
		row := Device{IP: d.IP, Vendor: d.Vendor, Kind: d.Kind, Model: d.Model, MAC: d.MAC, Serial: d.Serial, Open: d.Open, Cross: true}
		if row.MAC == "" {
			row.MAC = neighbors[d.IP]
		}
		if len(d.URLs) > 0 {
			row.URL = d.URLs[0]
		}
		if cameraVendor(row.Vendor) == "" {
			switch {
			case slices.Contains(d.Open, 8000) && !slices.Contains(d.Open, 37777):
				row.Vendor = "hikvision"
			case slices.Contains(d.Open, 37777) && !slices.Contains(d.Open, 8000):
				row.Vendor = "dahua"
			default:
				row.Vendor = vendorPorts[d.IP]
			}
		}
		identity := strings.ToUpper(strings.Join(append([]string{d.Kind, d.Model, d.Name}, d.Services...), " "))
		recorder := strings.Contains(identity, "NVR") || strings.Contains(identity, "录像") || strings.Contains(identity, "DS-76") || strings.Contains(identity, "DS-77") || isRecorderSeries(identity)
		if recorder && cameraVendor(row.Vendor) != "" {
			row.Kind = "录像机"
		} else if cameraVendor(row.Vendor) != "" && !cameraKind(row.Kind) &&
			(slices.Contains(d.Open, 8000) || slices.Contains(d.Open, 37777) || vendorPorts[d.IP] != "") {
			row.Kind, row.Unverified = "录像机待核对", true
		}
		result.Devices = append(result.Devices, row)
	}
	if found.Responded == 0 && (found.Attempted > 0 || len(found.Skipped) > 0) {
		result.Notes = append(result.Notes, "跨网段目标无回应（可能为 ICMP/端口被过滤或存在三层路由/ACL 限制）。可在获准的综合安防平台电脑运行免安装版，或在两侧接入交换机分别跑一轮对照。")
	} else if found.Attempted == 0 {
		result.Notes = append(result.Notes, "没有可自动复核的跨网段连接。可选择候选网段，或手动输入已授权的 NVR 地址。")
	}
	return result, nil
}

func candidateNetworks(local netip.Prefix, raw []string) []string {
	found := map[string]bool{}
	for _, item := range raw {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			ip, e := netip.ParseAddr(item)
			if e != nil || !PrivateIP(item) || local.Contains(ip) {
				continue
			}
			p = netip.PrefixFrom(ip, 24)
		}
		if p.Bits() >= 24 && PrivateIP(p.Addr().String()) && !local.Overlaps(p) {
			found[p.Masked().String()] = true
		}
	}
	out := make([]string, 0, len(found))
	for p := range found {
		out = append(out, p)
	}
	sort.Strings(out)
	return out[:min(24, len(out))]
}

func isRecorderSeries(identity string) bool {
	return strings.Contains(identity, "DS-78") || strings.Contains(identity, "DS-86") || strings.Contains(identity, "DS-96")
}
