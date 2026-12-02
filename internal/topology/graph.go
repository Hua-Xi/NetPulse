// Package topology keeps observations separate from operator-confirmed cabling.
package topology

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"net"
	"net/netip"
	"netpulse/internal/discovery"
	"sort"
	"strings"
)

type Node struct {
	NetworkKey string `json:"networkKey,omitempty"`
	AutoParent string `json:"autoParent,omitempty"`
	Uplink     bool   `json:"uplink,omitempty"`
	External   bool   `json:"external,omitempty"`
	Peer       string `json:"peer,omitempty"`
	ID         string `json:"id"`
	Label      string `json:"label"`
	IP         string `json:"ip"`
	MAC        string `json:"mac"`
	Parent     string `json:"parent"`
	Evidence   string `json:"evidence"`
	Fog        bool   `json:"fog"`
	Manual     bool   `json:"manual"`
}
type Graph struct {
	ClearedAt map[string]string `json:"clearedAt,omitempty"`
	HintIDs   []string          `json:"hintIDs,omitempty"`
	Cursor    int64             `json:"cursor"`
	Nodes     map[string]Node   `json:"nodes"`
	Hints     []string          `json:"hints"`
}

func Key(scope, ip, mac string) string {
	if ip, err := netip.ParseAddr(ip); err == nil {
		return "ip/" + ip.Unmap().String()
	}
	if a, e := net.ParseMAC(mac); e == nil && len(a) == 6 {
		return "mac/" + a.String()
	}
	return scope + "/" + ip
}
func serviceOnly(n Node) bool {
	return !n.Manual && n.MAC == "" && discovery.ServiceName(n.Label) && !strings.Contains(n.Evidence, " · ")
}

func (g *Graph) Add(n Node) {
	if n.ID == "" || loop(n.IP) || serviceOnly(n) {
		return
	}
	n.Label = discovery.CleanDeviceName(n.Label)
	if g.Nodes == nil {
		g.Nodes = map[string]Node{}
	}
	old, ok := g.Nodes[n.ID]
	if !ok && len(g.Nodes) >= 16000 {
		return
	}
	if ok {
		lastAutomatic := old.Parent
		if old.Manual {
			lastAutomatic = old.AutoParent
		}
		if strings.HasPrefix(lastAutomatic, "port/") && !strings.HasPrefix(n.Parent, "port/") {
			n.Parent = lastAutomatic
		}
		if old.Manual {
			n.AutoParent = n.Parent
			n.Manual = true
			n.Parent = old.Parent
		}
		if n.Label == "" || n.Label == n.IP {
			if label := discovery.CleanDeviceName(old.Label); label != "" {
				n.Label = label
			}
		}
		if n.IP == "" {
			n.IP = old.IP
		}
		if n.MAC == "" {
			n.MAC = old.MAC
		}
		if !strings.Contains(old.Evidence, n.Evidence) && len(old.Evidence) < 384 {
			n.Evidence = strings.Trim(strings.Join([]string{old.Evidence, n.Evidence}, " · "), " ·")
		} else {
			n.Evidence = old.Evidence
		}
	}
	if n.Parent == n.ID || g.cycle(n.ID, n.Parent) {
		n.Parent = old.Parent
	}
	g.Nodes[n.ID] = n
}
func (g Graph) cycle(child, parent string) bool {
	for i := 0; parent != ""; i++ {
		if parent == child || i > len(g.Nodes) {
			return true
		}
		parent = g.Nodes[parent].Parent
	}
	return false
}
func (g *Graph) Mount(child, parent string) error {
	n, ok := g.Nodes[child]
	if !ok || child == localRoot || (parent != localRoot && g.Nodes[parent].ID == "") || g.cycle(child, parent) {
		return errors.New("请选择两个已有节点，挂载不能形成环")
	}
	if !n.Manual {
		n.AutoParent = n.Parent
	}
	n.Manual = true
	n.Parent = parent
	g.Nodes[child] = n
	return nil
}

// ResetMounts restores the last observed parent. Older graphs without this
// observation fall back to the local root until the next observation arrives.
func (g *Graph) ResetMounts(child string, all bool) error {
	if !all && !g.Nodes[child].Manual {
		return errors.New("请选择已人工挂载的节点")
	}
	restored := []string{}
	for id, n := range g.Nodes {
		if !n.Manual || (!all && child != id) {
			continue
		}
		n.Manual = false
		n.Parent = n.AutoParent
		n.AutoParent = ""
		if _, ok := g.Nodes[n.Parent]; !ok {
			n.Parent = ""
		}
		g.Nodes[id] = n
		restored = append(restored, id)
	}
	sort.Strings(restored)
	for _, id := range restored {
		n := g.Nodes[id]
		if g.cycle(id, n.Parent) {
			n.Parent = ""
			g.Nodes[id] = n
		}
	}
	return nil
}
func (g *Graph) Observe(scope, gateway, gwMAC, ip, mac, label, source string, unknown bool, linkPort ...string) {
	if loop(ip) || ip == "" && mac == "" || serviceOnly(Node{Label: label, MAC: mac, Evidence: source}) {
		return
	}
	anchor := "link/" + scope
	if gateway != "" {
		anchor = Key(scope, gateway, gwMAC)
	}
	g.Add(Node{ID: anchor, Label: "网关 / " + gateway, IP: gateway, MAC: gwMAC, Evidence: "本地接入点", Fog: gateway == ""})
	if gateway == "" {
		n := g.Nodes[anchor]
		n.Label = scope
		g.Nodes[anchor] = n
	}
	id := Key(anchor, ip, mac)
	if ip == gateway && ip != "" {
		id = anchor
	}
	if id == anchor {
		return
	}
	parent := anchor
	if len(linkPort) > 0 && linkPort[0] != "" && g.Nodes[linkPort[0]].ID != "" {
		parent = linkPort[0]
	} else if unknown || !strings.Contains(source, "LLDP") && !strings.Contains(source, "CDP") {
		parent = g.unconfirmedGroup(anchor, ip)
	}
	g.Add(Node{ID: id, Parent: parent, IP: ip, MAC: mac, Label: label, Evidence: source})
}

// Group unresolved devices by gateway and IPv4 prefix. This is not a physical switch.
func (g *Graph) unconfirmedGroup(anchor, ip string) string {
	prefix := "未知地址"
	if a, err := netip.ParseAddr(ip); err == nil && a.Unmap().Is4() {
		prefix = netip.PrefixFrom(a.Unmap(), 24).Masked().String()
	} else if err == nil {
		prefix = a.String()
	}
	id := "fog/" + anchor + "/" + prefix
	if _, ok := g.Nodes[id]; !ok {
		g.Add(Node{ID: id, Parent: anchor, Label: prefix, Evidence: "下联方式未确认", Fog: true})
	}
	return id
}

// NormalizeGroups upgrades the old one-segment-per-anchor format on load.
// Explicit operator mounts and advertised ports retain their original identities.
func (g *Graph) NormalizeGroups() {
	for id, n := range g.Nodes {
		group := g.Nodes[n.Parent]
		if !n.Manual && !group.Manual && strings.HasPrefix(group.ID, "segment/") {
			n.Parent = g.unconfirmedGroup(group.Parent, n.IP)
			g.Nodes[id] = n
		}
	}
}

func (g *Graph) Guide() {
	g.Hints = []string{}
	counts := map[string]int{}
	for _, n := range g.Nodes {
		counts[n.Parent]++
	}
	for _, n := range g.Nodes {
		if n.Fog && counts[n.ID] > 0 {
			g.Hints = append(g.Hints, fmt.Sprintf("到 %s 所在区域或机柜换口补扫，核对 %d 个下联观测。", n.Label, counts[n.ID]))
		}
	}
	sort.Strings(g.Hints)
}

type Pin struct {
	IP    string  `json:"ip"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}
type Map struct {
	CAD   *Drawing `json:"cad,omitempty"`
	Photo string   `json:"photo"`
	Pins  []Pin    `json:"pins"`
}

func (m Map) Validate() error {
	if len(m.Pins) > 64 {
		return errors.New("每张图最多 64 个标点")
	}
	if m.CAD != nil {
		if m.Photo != "" {
			return errors.New("只能选择一种底图")
		}
		if e := m.CAD.validate(); e != nil {
			return e
		}
	} else {
		prefix, b64, ok := strings.Cut(m.Photo, ",")
		if !ok || len(b64) > 6<<20 || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") {
			return errors.New("请选择不超过 4 MiB 的 PNG 或 JPEG")
		}
		data, e := base64.StdEncoding.DecodeString(b64)
		if e != nil || len(data) > 4<<20 {
			return errors.New("图片编码或大小无效")
		}
		c, f, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || "data:image/"+f+";base64" != prefix || int64(c.Width)*int64(c.Height) > 24000000 {
			return errors.New("底图格式或分辨率无效")
		}
	}
	seen := map[string]bool{}
	for _, p := range m.Pins {
		a, e := netip.ParseAddr(p.IP)
		if e != nil || a.IsMulticast() || a.IsUnspecified() || a.String() != p.IP || seen[p.IP] || math.IsNaN(p.X) || math.IsNaN(p.Y) || p.X < 0 || p.X > 1 || p.Y < 0 || p.Y > 1 || len(p.Label) > 160 {
			return errors.New("标点 IP、位置或名称无效")
		}
		seen[p.IP] = true
	}
	return nil
}
