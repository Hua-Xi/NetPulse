package ipam

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"netpulse/internal/envcheck"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"strings"
)

type Note struct {
	IP       string `json:"ip"`
	Note     string `json:"note"`
	Reserved bool   `json:"reserved"`
}
type Cell struct {
	Ledger []storage.PointEntry `json:"ledger,omitempty"`
	Note
	Status   string `json:"status"`
	MAC      string `json:"mac"`
	Name     string `json:"name"`
	Seen     string `json:"seen"`
	Evidence string `json:"evidence"`
}
type Matrix struct {
	CIDR    string  `json:"cidr"`
	Cells   []Cell  `json:"cells"`
	Used    int     `json:"used"`
	Free    int     `json:"free"`
	Percent float64 `json:"percent"`
	Warning bool    `json:"warning"`
}

func prefix(raw string) (netip.Prefix, error) {
	p, e := netip.ParsePrefix(raw)
	if e != nil || p.Bits() != 24 || !p.Addr().Is4() {
		return netip.Prefix{}, errors.New("请填写 IPv4 /24 网段")
	}
	return p.Masked(), nil
}
func Save(ctx context.Context, s *storage.Store, n Note) error {
	a, e := netip.ParseAddr(n.IP)
	if e != nil || !a.Is4() || a.As4()[3] == 0 || a.As4()[3] == 255 || len(n.Note) > 512 {
		return errors.New("地址或备注无效")
	}
	if !n.Reserved && strings.TrimSpace(n.Note) == "" {
		return s.DeleteDocument(ctx, "ipam", n.IP)
	}
	return s.PutDocument(ctx, "ipam", n.IP, n)
}
func Build(raw, gw string, assets []inventory.Asset, reports []scanner.Report, arp map[string]string, notes []Note) (Matrix, error) {
	p, e := prefix(raw)
	if e != nil {
		return Matrix{}, e
	}
	m := Matrix{CIDR: p.String(), Cells: make([]Cell, 254)}
	for i, a := 0, p.Addr().Next(); i < 254; i, a = i+1, a.Next() {
		m.Cells[i] = Cell{Note: Note{IP: a.String()}, Status: "free", Evidence: "无占用记录，分配前应再次探活"}
	}
	find := func(ip string) *Cell {
		a, e := netip.ParseAddr(ip)
		if e != nil || !p.Contains(a) {
			return nil
		}
		last := int(a.As4()[3])
		if last < 1 || last > 254 {
			return nil
		}
		return &m.Cells[last-1]
	}
	mac := func(v string) string {
		h, e := net.ParseMAC(v)
		if e != nil {
			return ""
		}
		return h.String()
	}
	for _, a := range assets {
		if c := find(a.Last.Address); c != nil {
			if a.Spot != "" || a.Serial != "" || a.Model != "" {
				entry := storage.PointEntry{Spot: a.Spot}
				entry.IP, entry.MAC, entry.Serial, entry.Model, entry.Name = a.Last.Address, a.Last.MAC, a.Serial, a.Model, a.Name
				c.Ledger = append(c.Ledger, entry)
			}
			c.Name = a.Name
			c.MAC = mac(a.Last.MAC)
			c.Status = "historical"
			c.Seen = a.Seen
			c.Evidence = "资产台账占用"
		}
	}
	visited := map[string]bool{} // Reports are newest first; compare only observations in the same scan.
	for _, r := range reports {
		seen := map[string]string{}
		for _, h := range r.Hosts {
			c := find(h.Address)
			if c == nil {
				continue
			}
			if visited[h.Address] {
				if c.Status == "free" && (h.State == "up" || h.State == "online" || mac(h.MAC) != "") {
					c.Status = "historical"
					c.MAC = mac(h.MAC)
					c.Evidence = "曾经在线，最近扫描未确认在线"
				}
				continue
			}
			hw := mac(h.MAC)
			prev := seen[h.Address]
			if prev != "" && hw != "" && hw != prev {
				c.Status = "conflict"
				c.Evidence = "同轮出现不同 MAC"
				continue
			}
			if hw != "" || prev == "" {
				seen[h.Address] = hw
			}
			if c.Status == "conflict" {
				continue
			}
			if hw != "" {
				c.MAC = hw
			}
			if c.Name == "" {
				c.Name = h.Name
			}
			c.Seen = r.Time
			if h.State == "up" || h.State == "online" {
				c.Status = "online"
				c.Evidence = "最近扫描在线"
			} else if c.Status != "free" || hw != "" || h.State == "flapping" {
				c.Status = "historical"
				c.Evidence = "历史占用，最近扫描未确认在线"
			}
		}
		for ip := range seen {
			visited[ip] = true
		}
	}
	for ip, v := range arp {
		c := find(ip)
		hw := mac(v)
		if c == nil || hw == "" {
			continue
		}
		if c.Status == "conflict" || (c.MAC != "" && c.MAC != hw) {
			c.Status = "conflict"
			c.Evidence = "观测 MAC 与邻居缓存不一致，需复核"
		} else {
			if c.Status != "online" {
				c.Status = "neighbor"
				c.Evidence = "本机邻居缓存可能过期，在线状态待核实"
			}
		}
		c.MAC = hw
	}
	for _, n := range notes {
		if c := find(n.IP); c != nil {
			c.Note = n
			if n.Reserved && c.Status != "conflict" && c.Status != "online" {
				c.Status = "reserved"
				c.Evidence = "手动预留"
			}
		}
	}
	if c := find(gw); c != nil && c.Status != "conflict" {
		c.Status = "gateway"
		c.Evidence = "当前默认网关"
	}
	for i := range m.Cells {
		c := &m.Cells[i]
		if len(c.Ledger) > 1 {
			c.Status = "conflict"
			c.MAC = ""
			c.Evidence = "此地址登记了多台设备，请按 MAC 与完整序列号核对"
		}
		if c.Status != "free" {
			m.Used++
		}
	}
	m.count()
	return m, nil
}
func (m *Matrix) count() {
	m.Free = 254 - m.Used
	m.Percent = float64((m.Used*10000+127)/254) / 100
	m.Warning = m.Used*100 >= 85*254
}

// Overlay current interface assignments without persisting them in a project.
// The same IP may already be reserved, in the ledger or in ARP.
func protectInterfaces(m *Matrix, local []string, gateways map[string]bool) {
	own := make(map[string]bool, len(local))
	for _, ip := range local {
		own[ip] = true
	}
	for i := range m.Cells {
		c := &m.Cells[i]
		if c.Status == "conflict" || (!own[c.IP] && !gateways[c.IP]) {
			continue
		}
		if c.Status == "free" {
			m.Used++
		}
		if own[c.IP] {
			c.Status = "local"
			c.Evidence = "本机网卡正在使用，请勿分配给其他设备"
		} else {
			c.Status = "gateway"
			c.Evidence = "本机网卡的网关，请勿分配给其他设备"
		}
	}
	m.count()
}

func Read(ctx context.Context, s *storage.Store, raw string) (Matrix, error) {
	p, e := prefix(raw)
	if e != nil {
		return Matrix{}, e
	}
	assets, e := s.Assets(ctx)
	if e != nil {
		return Matrix{}, e
	}
	notes := []Note{}
	keys, e := s.DocumentNames(ctx, "ipam")
	if e != nil {
		return Matrix{}, e
	}
	for _, k := range keys {
		a, _ := netip.ParseAddr(k)
		if !p.Contains(a) {
			continue
		}
		var v Note
		if e = s.Document(ctx, "ipam", k, &v); e != nil {
			return Matrix{}, e
		}
		notes = append(notes, v)
	}
	var reports []scanner.Report
	for offset := 0; ; {
		rows, e := s.ScanPage(ctx, 40, offset)
		if e != nil {
			return Matrix{}, e
		}
		for _, row := range rows {
			r, e := s.Scan(ctx, row.ID)
			if e != nil {
				return Matrix{}, e
			}
			hosts := []scanner.Host{}
			for _, h := range r.Hosts {
				a, _ := netip.ParseAddr(h.Address)
				if p.Contains(a) {
					hosts = append(hosts, scanner.Host{Address: h.Address, MAC: h.MAC, State: h.State, Name: h.Name})
				}
			}
			if len(hosts) > 0 {
				reports = append(reports, scanner.Report{Time: r.Time, Hosts: hosts})
			}
		}
		if len(rows) < 40 {
			break
		}
		offset += len(rows)
	}
	arp, _ := envcheck.ARP(ctx)
	m, err := Build(raw, "", assets, reports, arp, notes)
	if err == nil {
		protectInterfaces(&m, envcheck.LocalIPv4(p.Contains), envcheck.Gateways(0))
	}
	return m, err
}
