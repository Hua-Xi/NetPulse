// Package mactrace follows forwarding-table observations on switches configured in one site.
package mactrace

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Hop struct {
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

var roots = []string{classic, vlan, bridge, ifName, ifDesc, localID, localDesc, remote, sysName}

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
func targetMAC(ctx context.Context, db *storage.Store, target string) (string, error) {
	if m := mac(target); m != "" {
		return m, nil
	}
	ip, e := netip.ParseAddr(target)
	if e != nil || ip.Zone() != "" {
		return "", errors.New("请输入单播 IP 或六字节 MAC 地址")
	}
	candidates := map[string]bool{}
	arp, _ := envcheck.ARP(ctx)
	if m := mac(arp[ip.String()]); m != "" {
		candidates[m] = true
	}
	assets, e := db.Assets(ctx)
	if e != nil {
		return "", e
	}
	for _, a := range assets {
		if a.Last.Address == ip.String() {
			if m := mac(a.Last.MAC); m != "" {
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
func Run(ctx context.Context, db *storage.Store, target string) (Report, error) {
	r := Report{Hops: []Hop{}, Notes: []string{}}
	if db == nil {
		return r, errors.New("请先打开现场项目")
	}
	target = strings.TrimSpace(target)
	m, e := targetMAC(ctx, db, target)
	if e != nil {
		return r, e
	}
	r.Target = target
	r.MAC = m
	ids, e := db.DocumentNames(ctx, "vault-snmp")
	if e != nil {
		return r, e
	}
	peers := []string{}
	for _, id := range ids {
		if a, e := netip.ParseAddr(id); e == nil && !a.IsMulticast() && !a.IsUnspecified() {
			peers = append(peers, id)
		}
	}
	if len(peers) == 0 {
		return r, errors.New("本项目没有保存 SNMP 凭据的交换机，请先在交换机端口体检中读取设备并保存团体名")
	}
	if len(peers) > 128 {
		return r, errors.New("一次最多核对 128 台已配置的交换机")
	}
	read := func(ctx context.Context, ip string) (map[string]map[string]string, error) {
		k, e := (vault.Slot{Namespace: "snmp", Name: ip}).Get(ctx, db)
		if e != nil || len(k) == 0 {
			return nil, errors.New("无法读取本用户凭据")
		}
		defer clear(k)
		data, e := snmpaudit.WalkColumns(ctx, ip, k, roots)
		// Vendor-provided display strings are untrusted. Never echo a saved community.
		for _, col := range data {
			for id, s := range col {
				if strings.Contains(s, string(k)) {
					col[id] = ""
				}
			}
		}
		return data, e
	}
	return trace(ctx, r, peers, read)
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
func analyze(ip, target string, t map[string]map[string]string) observation {
	o := observation{ip: ip, name: name(t[sysName]["0"])}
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
	for port, ms := range learned {
		if !ms[target] {
			continue
		}
		idx := t[bridge][port]
		n, d := name(t[ifName][idx]), name(t[ifDesc][idx])
		label := n
		if label == "" {
			label = d
		}
		if label == "" {
			label = "桥端口 " + port
		}
		h := hit{Hop: Hop{Switch: ip, Name: o.name, Port: label, Count: len(ms)}}
		for id, peer := range t[remote] {
			k := strings.Split(id, ".")
			if len(k) != 3 {
				continue
			}
			// LLDP local port IDs, ifIndex and bridge-port numbers are separate namespaces.
			a, b := name(t[localID][k[1]]), name(t[localDesc][k[1]])
			if (n != "" && (a == n || b == n)) || (d != "" && (a == d || b == d)) {
				h.neighbors = append(h.neighbors, name(peer))
			}
		}
		switch {
		case len(h.neighbors) > 0:
			h.Role = "已发现 LLDP 邻居"
		case h.Count > 1:
			h.Role = fmt.Sprintf("该口下联可能是傻瓜交换机或 AP（含 %d 个 MAC）", h.Count)
		default:
			h.Role = "终端接入口候选（仅学到目标 MAC）"
		}
		o.hits = append(o.hits, h)
	}
	sort.Slice(o.hits, func(i, j int) bool { return o.hits[i].Port < o.hits[j].Port })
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
				if n == i || len(rows[n].hits) != 1 {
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
				row.hits[j].Role = "级联到 " + rows[n].name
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
		if len(chain) == count && len(rows[start].hits[0].neighbors) == 0 {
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
