// Package mactrace follows forwarding-table observations on switches configured in one site.
package mactrace

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse.mobile/internal/site"
	"netpulse.mobile/internal/snmpaudit"

	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Hop struct {
	Uplink bool   `json:"uplink"`
	Switch string `json:"switch"`
	Name   string `json:"name"`
	Port   string `json:"port"`
	Role   string `json:"role"`
	Count  int    `json:"count"`
}
type Report struct {
	Target     string   `json:"target"`
	MAC        string   `json:"mac"`
	Conclusion string   `json:"conclusion"`
	Hops       []Hop    `json:"hops"`
	Notes      []string `json:"notes"`
}

const (
	classic   = "1.3.6.1.2.1.17.4.3.1.2"
	vlan      = "1.3.6.1.2.1.17.7.1.2.2.1.2"
	bridge    = "1.3.6.1.2.1.17.1.4.1.2"
	ifName    = "1.3.6.1.2.1.31.1.1.1.1"
	ifDesc    = "1.3.6.1.2.1.2.2.1.2"
	localID   = "1.0.8802.1.1.2.1.3.7.1.3"
	localDesc = "1.0.8802.1.1.2.1.3.7.1.4"
	remote    = "1.0.8802.1.1.2.1.4.1.1.9"
	sysName   = "1.3.6.1.2.1.1.5"
)

const capabilities = "1.0.8802.1.1.2.1.4.1.1.12"
const egress = "1.3.6.1.2.1.17.7.1.4.2.1.4"
const untagged = "1.3.6.1.2.1.17.7.1.4.2.1.5"
const lag = "1.2.840.10006.300.43.1.2.1.1.13"

var roots = []string{egress, untagged, lag, classic, vlan, bridge, ifName, ifDesc, localID, localDesc, remote, capabilities, sysName}

func mac(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 12 {
		s = s[:2] + ":" + s[2:4] + ":" + s[4:6] + ":" + s[6:8] + ":" + s[8:10] + ":" + s[10:]
	}
	v, e := net.ParseMAC(s)
	if e != nil || len(v) != 6 || v[0]&1 != 0 || v.String() == "00:00:00:00:00:00" {
		return ""
	}
	return v.String()
}
func targetMAC(p site.Package, arp map[string]string, target string) (string, error) {
	if m := mac(target); m != "" {
		return m, nil
	}
	ip, e := netip.ParseAddr(target)
	if e != nil || ip.Zone() != "" {
		return "", errors.New("请输入单播 IP 或六字节 MAC 地址")
	}
	candidates := map[string]bool{}

	if m := mac(arp[ip.String()]); m != "" {
		candidates[m] = true
	}
	for _, a := range p.Assets {
		if a.Device.IP == ip.String() {
			if m := mac(a.Device.MAC); m != "" {
				candidates[m] = true
			}
		}
	}
	if len(candidates) > 1 {
		return "", errors.New("这个 IP 对应多个 MAC，请核对设备并输入指定 MAC")
	}
	for m := range candidates {
		return m, nil
	}
	return "", errors.New("本机 ARP 和现场资产里都没有这个 IP 的 MAC，请直接填写 MAC")
}

type Peer struct {
	Target    string `json:"target"`
	Community string `json:"community"`
	Version   string `json:"version"`
}

func Run(ctx context.Context, p site.Package, arp map[string]string, target string, selected []Peer) (Report, error) {
	r := Report{Target: strings.TrimSpace(target), Hops: []Hop{}, Notes: []string{}}
	targetMac, e := targetMAC(p, arp, r.Target)
	if e != nil {
		return r, e
	}
	r.MAC = targetMac
	if len(selected) < 1 || len(selected) > 12 {
		return r, errors.New("请选择 1–12 台已获管理权限的交换机")
	}
	devices := map[string]Peer{}
	var peers []string
	for _, d := range selected {
		a, e := netip.ParseAddr(d.Target)
		if e != nil || !(a.IsPrivate() || a.IsLinkLocalUnicast()) || a.Zone() != "" || d.Community == "" || len(d.Community) > 128 || strings.ContainsAny(d.Community, "\x00\r\n") || (d.Version != "1" && d.Version != "2c") {
			return r, errors.New("请核对管理地址、版本与只读团体名")
		}
		id := a.Unmap().String()
		if _, exists := devices[id]; exists {
			return r, errors.New("管理地址重复")
		}
		devices[id] = d
		peers = append(peers, id)
	}
	return trace(ctx, r, peers, func(ctx context.Context, id string) (map[string]map[string]string, error) {
		d := devices[id]
		return snmpaudit.WalkColumns(ctx, id, []byte(d.Community), roots, d.Version)
	})
}

func taggedTrunks(t map[string]map[string]string) map[int]bool {
	// Current VLAN entries can include several time-filter rows. Interpret the
	// newest bitmap per VLAN once, regardless of the number of learned MACs.
	latest := map[uint64]uint64{}
	for id := range t[egress] {
		ts, vlan, ok := strings.Cut(id, ".")
		mark, e1 := strconv.ParseUint(ts, 10, 32)
		vid, e2 := strconv.ParseUint(vlan, 10, 12)
		if ok && e1 == nil && e2 == nil && vid > 0 && vid < 4095 {
			latest[vid] = max(latest[vid], mark)
		}
	}
	count := map[int]int{}
	tagged := map[int]bool{}
	for vid, mark := range latest {
		id := strconv.FormatUint(mark, 10) + "." + strconv.FormatUint(vid, 10)
		ports, err := hex.DecodeString(t[egress][id])
		if err != nil {
			continue
		}
		u, _ := hex.DecodeString(t[untagged][id])
		for j, b := range ports {
			if b == 0 {
				continue
			}
			for bit := 0; bit < 8; bit++ {
				mask := byte(0x80) >> bit
				if b&mask == 0 {
					continue
				}
				i := j*8 + bit + 1
				count[i]++
				if j < len(u) && u[j]&mask == 0 {
					tagged[i] = true
				}
			}
		}
	}
	for port := range tagged {
		if count[port] < 2 {
			delete(tagged, port)
		}
	}
	return tagged
}

type remotePort struct {
	names  []string
	uplink bool
}

func neighborPorts(t map[string]map[string]string) map[string]remotePort {
	ids := map[string]bool{}
	for id := range t[remote] {
		ids[id] = true
	}
	for id := range t[capabilities] {
		ids[id] = true
	}
	out := map[string]remotePort{}
	for id := range ids {
		k := strings.Split(id, ".")
		if len(k) != 3 {
			continue
		}
		b, err := hex.DecodeString(t[capabilities][id])
		isBridge := err == nil && len(b) > 0 && b[0]&0x28 != 0
		peer := name(t[remote][id])
		a, d := name(t[localID][k[1]]), name(t[localDesc][k[1]])
		aliases := []string{a}
		if a != d {
			aliases = append(aliases, d)
		}
		for _, alias := range aliases {
			if alias == "" {
				continue
			}
			n := out[alias]
			n.uplink = n.uplink || isBridge
			if peer != "" {
				n.names = append(n.names, peer)
			}
			out[alias] = n
		}
	}
	return out
}

type hit struct {
	Hop
	neighbors []string
}
type observation struct {
	ip, name string
	hits     []hit
	err      bool
}
type reader func(context.Context, string) (map[string]map[string]string, error)

func trace(ctx context.Context, r Report, peers []string, read reader) (Report, error) {
	rows := make([]observation, len(peers))
	jobs := make(chan int, len(peers))
	for i := range peers {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for i := 0; i < min(6, len(peers)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				sub, done := context.WithTimeout(ctx, 12*time.Second)
				tabs, e := read(sub, peers[j])
				done()
				if e != nil {
					rows[j] = observation{ip: peers[j], err: true}
					continue
				}
				rows[j] = analyze(peers[j], r.MAC, tabs)
			}
		}()
	}
	wg.Wait()
	if e := ctx.Err(); e != nil {
		return r, e
	}
	return link(r, rows), nil
}
func name(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 128 || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || r == unicode.ReplacementChar }) >= 0 {
		return ""
	}
	return s
}
func fdbMAC(s string, isVLAN bool) string {
	p := strings.Split(s, ".")
	if isVLAN {
		if len(p) != 7 {
			return ""
		}
		p = p[1:]
	} else if len(p) != 6 {
		return ""
	}
	var b [6]byte
	for i, v := range p {
		n, e := strconv.ParseUint(v, 10, 8)
		if e != nil {
			return ""
		}
		b[i] = byte(n)
	}
	return mac(net.HardwareAddr(b[:]).String())
}

// summarizeForwarding deduplicates the same MAC appearing in BRIDGE and Q-BRIDGE.
func summarizeForwarding(ip string, t map[string]map[string]string) []learnedPort {
	switchName := name(t[sysName]["0"])
	var ports []learnedPort
	learned := map[string]map[string]bool{}
	for _, root := range []string{classic, vlan} {
		for idx, port := range t[root] {
			n, e := strconv.Atoi(port)
			if e != nil || n <= 0 {
				continue
			}
			m := fdbMAC(idx, root == vlan)
			if m == "" {
				continue
			}
			if learned[port] == nil {
				learned[port] = map[string]bool{}
			}
			learned[port][m] = true
		}
	}
	trunks := taggedTrunks(t)
	neighbors := neighborPorts(t)
	for port, ms := range learned {
		idx := t[bridge][port]
		n, d := name(t[ifName][idx]), name(t[ifDesc][idx])
		label := n
		if label == "" {
			label = d
		}
		if label == "" {
			label = "桥端口 " + port
		}
		h := hit{Hop: Hop{Switch: ip, Name: switchName, Port: label, Count: len(ms)}}
		// Match LLDP port descriptions to IF-MIB names; their numeric IDs need not agree.
		local, fromName := neighbors[n]
		desc, fromDesc := neighbors[d]
		h.neighbors = append(h.neighbors, local.names...)
		if d != n {
			h.neighbors = append(h.neighbors, desc.names...)
		}
		h.Uplink = local.uplink || desc.uplink
		hasLLDP := fromName || fromDesc
		num, _ := strconv.Atoi(port)
		h.Uplink = h.Uplink || trunks[num] || t[lag][idx] != "" && t[lag][idx] != "0"
		switch {
		case h.Uplink:
			h.Role = "存在交换、路由、Trunk 或聚合证据，已排除为终端落点"
		case hasLLDP && h.Count == 1:
			h.Role = "该端口有 LLDP 邻居，仅学到目标 MAC"
		case h.Count > 1:
			h.Role = fmt.Sprintf("该口下联可能是傻瓜交换机或 AP（含 %d 个 MAC）", h.Count)
		default:
			h.Role = "终端接入口候选（仅学到目标 MAC）"
		}
		ports = append(ports, learnedPort{h, ms, hasLLDP, idx != "" && idx != "0"})
	}
	sort.Slice(ports, func(i, j int) bool { return ports[i].Port < ports[j].Port })
	return ports
}

type learnedPort struct {
	hit
	macs    map[string]bool
	hasLLDP bool
	mapped  bool
}

func analyze(ip, target string, t map[string]map[string]string) observation {
	o := observation{ip: ip, name: name(t[sysName]["0"])}
	for _, p := range summarizeForwarding(ip, t) {
		if p.macs[target] {
			o.hits = append(o.hits, p.hit)
		}
	}
	return o
}
func link(r Report, rows []observation) Report {
	// A single chain requires unique identifiers and a single observed ingress per switch.
	sort.Slice(rows, func(i, j int) bool { return rows[i].ip < rows[j].ip })
	ids := map[string][]int{}
	count := 0
	ambiguous := false
	for i, row := range rows {
		if row.err {
			r.Notes = append(r.Notes, row.ip+" 未能读取交换机转发表")
			continue
		}
		if row.name != "" {
			k := strings.ToLower(row.name)
			ids[k] = append(ids[k], i)
		}
		count += len(row.hits)
		if len(row.hits) > 1 {
			ambiguous = true
		}
	}
	if len(r.Notes) == len(rows) {
		r.Conclusion = "所选交换机均未成功读取转发表，无法定位终端。"
		return r
	}
	if count == 0 {
		r.Conclusion = "已读取的转发表未命中目标 MAC，请核对 VLAN、设备活动与 SNMP 读取范围。"
		return r
	}
	next := map[int]int{}
	incoming := map[int]int{}
	for i, row := range rows {
		for j, h := range row.hits {
			for _, peer := range h.neighbors {
				found := ids[strings.ToLower(peer)]
				if len(found) != 1 {
					continue
				}
				n := found[0]
				if n == i {
					continue
				}
				row.hits[j].Uplink = true
				row.hits[j].Role = "级联到 " + rows[n].name
				if len(rows[n].hits) != 1 {
					continue
				}
				if old, ok := next[i]; ok {
					if old != n {
						ambiguous = true
					}
					continue
				}
				next[i] = n
				incoming[n]++
				if incoming[n] > 1 {
					ambiguous = true
				}
			}
		}
	}
	var start int
	starts := 0
	for i, row := range rows {
		if len(row.hits) == 1 && incoming[i] == 0 {
			start = i
			starts++
		}
	}
	if starts == 1 && !ambiguous {
		seen := map[int]bool{}
		chain := []Hop{}
		for !seen[start] {
			seen[start] = true
			chain = append(chain, rows[start].hits[0].Hop)
			n, ok := next[start]
			if !ok {
				break
			}
			start = n
		}
		if len(chain) == count && !rows[start].hits[0].Uplink {
			r.Hops = chain
			h := chain[len(chain)-1]
			r.Conclusion = "已查设备中的落点：" + h.Name + "（" + h.Switch + "） " + h.Port + " · " + h.Role
			return r
		}
	}
	for _, row := range rows {
		for _, h := range row.hits {
			r.Hops = append(r.Hops, h.Hop)
		}
	}
	r.Conclusion = "下列端口学到了目标 MAC，邻居证据不足或存在多个方向，暂不能串成唯一物理路径。"
	return r
}

// Endpoints emits only single-MAC, single-port observations. Graph assembly
// separately requires a unique matching asset; a forwarding entry alone does
// not identify a device or prove a direct cable.
type Endpoint struct{ Port, MAC string }

func Endpoints(ctx context.Context, peer Peer) ([]Endpoint, error) {
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	data, err := snmpaudit.WalkColumns(ctx, peer.Target, []byte(peer.Community), roots, peer.Version)
	if err != nil {
		return nil, err
	}
	return endpoints(peer.Target, data), nil
}
func endpoints(ip string, t map[string]map[string]string) []Endpoint {
	ports := summarizeForwarding(ip, t)
	portsPerMAC := map[string]int{}
	names := map[string]int{}
	for _, p := range ports {
		names[p.Port]++
		for m := range p.macs {
			portsPerMAC[m]++
		}
	}
	var result []Endpoint
	for _, p := range ports {
		if !p.mapped || p.Count != 1 || p.Uplink || p.hasLLDP || names[p.Port] != 1 {
			continue
		}
		for m := range p.macs {
			if portsPerMAC[m] == 1 {
				result = append(result, Endpoint{p.Port, m})
			}
		}
	}
	return result
}
