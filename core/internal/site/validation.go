package site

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
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (d *Drawing) validate() error {
	bad := errors.New("CAD 底图数据无效或超出容量")
	if len(d.Shapes) == 0 || len(d.Shapes) > 12000 || len(d.Hidden) > 256 {
		return bad
	}
	layers := map[string]bool{}
	count, total := 0, 0
	valid := func(v float64) bool { return !math.IsNaN(v) && math.Abs(v) <= 1e10 }
	for _, s := range d.Shapes {
		layers[s.Layer] = true
		count += len(s.Points)
		total += len(s.Text) + len(s.Layer)
		if len(s.Layer) > 200 || len(s.Text) > 4096 || count > 60000 || total > 1<<20 || len(layers) > 256 {
			return bad
		}
		for _, p := range s.Points {
			if !valid(p.X) || !valid(p.Y) || !valid(p.Bulge) {
				return bad
			}
		}
		if !valid(s.Radius) || !valid(s.Height) || !valid(s.Start) || !valid(s.End) {
			return bad
		}
		switch s.Kind {
		case "line", "poly":
			if len(s.Points) < 2 {
				return bad
			}
		case "circle", "arc":
			if len(s.Points) != 1 || s.Radius <= 0 {
				return bad
			}
		case "text":
			if len(s.Points) != 1 || s.Height <= 0 {
				return bad
			}
		default:
			return bad
		}
	}
	for _, l := range d.Hidden {
		if !layers[l] {
			return bad
		}
	}
	return nil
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
func validateGraph(g Graph) error {
	if len(g.Nodes) > 16384 {
		return errors.New("拓扑超出上限")
	}
	done := map[string]bool{}
	for id, n := range g.Nodes {
		if id == "" || n.ID != id {
			return errors.New("拓扑节点标识无效")
		}
		chain := map[string]bool{}
		for at := id; at != "" && !done[at]; at = g.Nodes[at].Parent {
			if _, ok := g.Nodes[at]; !ok {
				return errors.New("拓扑父节点不存在")
			}
			if chain[at] {
				return errors.New("拓扑节点形成循环")
			}
			chain[at] = true
		}
		for k := range chain {
			done[k] = true
		}
	}
	return nil
}

const MaxTargets = 24

func (w Workspace) Normalize() (Workspace, error) {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" || len(w.Name) > 128 {
		return w, errors.New("请输入工作区名称（最多128字节）")
	}
	if len(w.Targets) == 0 || len(w.Targets) > MaxTargets {
		return w, fmt.Errorf("每个工作区须有 1–%d 个目标", MaxTargets)
	}
	if w.Payload == 0 {
		w.Payload = 1400
	}
	if w.Burst == 0 {
		w.Burst = 1
	}
	if w.SpikeMS == 0 {
		w.SpikeMS = 100
	}
	if w.LossRounds == 0 {
		w.LossRounds = 3
	}
	if w.Burst < 1 || w.Burst > 8 || w.Payload < 1 || w.Payload > 1400 || w.SpikeMS < 1 || w.SpikeMS > 5000 || w.LossRounds < 1 || w.LossRounds > 30 {
		return w, errors.New("参数超限：载荷 1–1400B、突发 1–8 包、尖峰 1–5000ms、连续丢包 1–30 轮")
	}
	w.Targets = append([]Target(nil), w.Targets...)
	seen := map[string]bool{}
	for i, t := range w.Targets {
		t.IP = strings.TrimSpace(t.IP)
		t.Name = strings.TrimSpace(t.Name)
		t.Group = strings.TrimSpace(t.Group)
		t.Protocol = strings.ToLower(strings.TrimSpace(t.Protocol))
		a := net.ParseIP(t.IP)
		if a == nil && t.Protocol == "https" {
			// Accept hostnames in HTTPS workspaces; port is a separate field.
			if len(t.IP) > 253 || strings.ContainsAny(t.IP, "/@?#:%[]") || !validHTTPSHost(t.IP) {
				return w, fmt.Errorf("第 %d 个 HTTPS 主机名无效", i+1)
			}
			t.IP = strings.ToLower(t.IP)
		} else {
			if a == nil || a.IsMulticast() || a.IsUnspecified() || t.IP == "255.255.255.255" {
				return w, fmt.Errorf("第 %d 个目标需为单播 IPv4 / IPv6 地址", i+1)
			}
			t.IP = a.String()
		}
		if len(t.Name) > 128 || len(t.Group) > 128 {
			return w, errors.New("目标名和分组最多128字节")
		}
		if t.Name == "" {
			t.Name = t.IP
		}
		if t.Group == "" {
			t.Group = "未分组"
		}
		if t.Protocol == "" || t.Protocol == "ping" {
			t.Protocol = "icmp"
		}
		if t.Role == "" && (strings.Contains(t.Group, "汇聚") || strings.Contains(t.Group, "核心")) {
			t.Role = "core"
		}
		switch t.Protocol {
		case "icmp":
			t.Port = 0
		case "tcp":
			if t.Port == 0 {
				t.Port = 80
			}
		case "https":
			if t.Port == 0 {
				t.Port = 443
			}
		case "dns":
			if t.Port == 0 {
				t.Port = 53
			}
		default:
			return w, fmt.Errorf("第 %d 个目标仅支持 ICMP / TCP / DNS / HTTPS", i+1)
		}
		if t.Port < 0 || t.Port > 65535 {
			return w, fmt.Errorf("第 %d 个目标端口超出范围", i+1)
		}
		key := fmt.Sprintf("%s/%s/%d", t.IP, t.Protocol, t.Port)
		if seen[key] {
			return w, fmt.Errorf("第 %d 个目标重复", i+1)
		}
		seen[key] = true
		w.Targets[i] = t
	}
	return w, nil
}
func validHTTPSHost(s string) bool {
	for _, part := range strings.Split(s, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

var titles = map[string]string{"health": "五步体检", "discover": "直连网段找设备", "blame": "分层诊断", "radar": "二层雷达", "snmp": "交换机端口体检"}

func (b Book) Validate() error {
	if b.Name != strings.TrimSpace(b.Name) || len([]rune(b.Name)) < 1 || len([]rune(b.Name)) > 48 || strings.IndexFunc(b.Name, unicode.IsControl) >= 0 || len(b.Steps) < 1 || len(b.Steps) > 12 {
		return errors.New("请填写剧本名和 1–12 个检查步骤")
	}
	for _, s := range b.Steps {
		if titles[s] == "" {
			return errors.New("剧本含有不支持的检查步骤")
		}
	}
	return nil
}
func (p Package) validateExtras() error {
	if e := validateGraph(p.Graph); e != nil {
		return e
	}
	if p.Map.Photo != "" || p.Map.CAD != nil || len(p.Map.Pins) > 0 {
		if e := p.Map.Validate(); e != nil {
			return e
		}
	}
	books := map[string]bool{}
	for _, b := range p.Books {
		if books[b.Name] {
			return errors.New("剧本重名")
		}
		books[b.Name] = true
		if e := b.Validate(); e != nil {
			return e
		}
	}
	for _, w := range p.Workspaces {
		if _, e := w.Normalize(); e != nil {
			return e
		}
	}
	for _, b := range p.Targets {
		if b.Target == "" || len(b.Target) > 2048 || utf8.RuneCountInString(b.Note) > 80 || strings.IndexFunc(b.Target, unicode.IsControl) >= 0 || strings.IndexFunc(b.Note, unicode.IsControl) >= 0 {
			return errors.New("星标目标或备注无效")
		}
		if strings.Contains(b.Target, "://") {
			u, e := url.Parse(b.Target)
			if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
				return errors.New("星标地址中含无效 URL 或凭据")
			}
		}
	}
	return nil
}
