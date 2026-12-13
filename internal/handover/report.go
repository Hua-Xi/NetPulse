// Package handover builds customer-facing documents from selected project observations.
package handover

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse/internal/auditlog"
	"netpulse/internal/baseline"
	"netpulse/internal/ipam"
	"netpulse/internal/projectio"
	"netpulse/internal/rectify"
	"netpulse/internal/storage"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type Asset struct {
	Serial      string `json:"serial,omitempty"`
	Model       string `json:"model,omitempty"`
	Spot        string `json:"spot,omitempty"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	IP          string `json:"ip"`
	MAC         string `json:"mac"`
	Port        string `json:"port"`
	Area        string `json:"area"`
	State       string `json:"state"`
	SeenAt      string `json:"seenAt"`
	ExitReading string `json:"exitReading"`
}
type Comparison struct {
	IP     string `json:"ip"`
	Before string `json:"before"`
	After  string `json:"after"`
	Result string `json:"result"`
}
type Report struct {
	CIDR       string           `json:"cidr"`
	Review     Review           `json:"review"`
	Board      rectify.Board    `json:"board"`
	Project    string           `json:"project"`
	At         string           `json:"at"`
	Assets     []Asset          `json:"assets"`
	Comparison []Comparison     `json:"comparison"`
	StageNote  string           `json:"stageNote"`
	EntryAt    string           `json:"entryAt"`
	ExitAt     string           `json:"exitAt"`
	IPAM       []ipam.Cell      `json:"-"`
	SwitchRows [][]string       `json:"-"`
	CameraRows [][]string       `json:"-"`
	Log        []auditlog.Event `json:"-"`
}

var sensitive = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://[^/\s]*@|(?:password|passwd|secret|credential|community|token|api[ _-]?key|密码|口令|密钥)\s*[:=： ]+\S+|BEGIN .*PRIVATE KEY)`)

func safe(s string) string {
	if sensitive.MatchString(s) {
		return "〔已隐藏〕"
	}
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s))
	return string(r[:min(512, len(r))])
}
func state(s string) string {
	switch strings.ToLower(s) {
	case "up", "online", "success", "在线":
		return "在线"
	case "flapping", "疑似休眠/抖动":
		return "疑似休眠/抖动"
	case "down", "offline", "timeout", "离线", "无响应":
		return "离线"
	}
	return "未确认"
}
func assets(ctx context.Context, db *storage.Store) ([]Asset, error) {
	vals, e := db.Assets(ctx)
	if e != nil {
		return nil, e
	}
	rows := []Asset{}
	for _, v := range vals {
		a, err := netip.ParseAddr(v.Last.Address)
		if err != nil {
			continue
		}
		id := sha256.Sum256([]byte(v.Key))
		name := v.Name
		if name == "" {
			name = v.Last.Name
		}
		var note ipam.Note
		if err := db.Document(ctx, "ipam", a.String(), &note); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		rows = append(rows, Asset{ID: fmt.Sprintf("NP-%X", id[:6]), Name: safe(name), IP: a.String(), MAC: safe(v.Last.MAC), Port: safe(note.Note), Area: safe(v.Area), State: state(v.Last.State), SeenAt: safe(v.Seen), Serial: safe(v.Serial), Model: safe(v.Model), Spot: safe(v.Spot)})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].IP == rows[j].IP {
			return rows[i].ID < rows[j].ID
		}
		return lessIP(rows[i].IP, rows[j].IP)
	})
	return rows, nil
}

type stageView struct {
	At       string
	States   map[string]string
	MAC      map[string]string `json:",omitempty"`
	Serial   map[string]string `json:",omitempty"`
	Conflict map[string]bool   `json:",omitempty"`
}

const identityWarning = "设备身份变化或不唯一，请核对"

func (v *stageView) observe(ip, status, mac, serial string, conflict bool, t time.Time, dates map[string]time.Time) {
	if old, ok := dates[ip]; ok {
		if old.After(t) {
			return
		}
		if old.Before(t) {
			delete(v.MAC, ip)
			delete(v.Serial, ip)
			delete(v.Conflict, ip)
		} else if v.States[ip] != state(status) {
			conflict = true
		}
	}
	dates[ip] = t
	v.States[ip] = state(status)
	if hw, e := net.ParseMAC(mac); e == nil && len(hw) == 6 && hw[0]&1 == 0 && hw.String() != "00:00:00:00:00:00" {
		if prev := v.MAC[ip]; prev != "" && prev != hw.String() {
			conflict = true
		}
		v.MAC[ip] = hw.String()
	}
	if sn := strings.TrimSpace(serial); sn != "" {
		if prev := v.Serial[ip]; prev != "" && prev != sn {
			conflict = true
		}
		v.Serial[ip] = sn
	}
	if conflict {
		v.Conflict[ip] = true
	}
}

func SaveStage(ctx context.Context, db *storage.Store, stage string) error {
	if stage != "entry" && stage != "exit" {
		return errors.New("请选择进场或离场")
	}
	var since time.Time
	if stage == "exit" {
		var entry stageView
		if e := db.Document(ctx, "handover-stage", "entry", &entry); e == nil {
			since, _ = time.Parse(time.RFC3339Nano, entry.At)
		} else if !errors.Is(e, sql.ErrNoRows) {
			return e
		}
	}
	if stage == "exit" && since.IsZero() {
		return errors.New("请先保存进场基线，再复测并保存离场基线")
	}
	view := stageView{At: time.Now().UTC().Format(time.RFC3339Nano), States: map[string]string{}, MAC: map[string]string{}, Serial: map[string]string{}, Conflict: map[string]bool{}}
	dates := map[string]time.Time{}
	add := func(ip, status, at, mac, serial string, conflict bool) {
		if _, e := netip.ParseAddr(ip); e != nil {
			return
		}
		t, _ := time.Parse(time.RFC3339Nano, at)
		if !since.IsZero() && !t.After(since) {
			return
		}
		view.observe(ip, status, mac, serial, conflict, t, dates)
	}
	rows, e := db.Assets(ctx)
	if e != nil {
		return e
	}
	for _, a := range rows {
		add(a.Last.Address, a.Last.State, a.Seen, a.Last.MAC, a.Last.Serial, a.Last.CameraConflict)
	}
	var h baseline.Snapshot
	if e = db.Document(ctx, "health", "current", &h); e == nil {
		for _, r := range h.Latency {
			st := r.Status
			switch {
			case strings.HasPrefix(st, "响应 "):
				st = "在线"
			case strings.HasPrefix(st, "无响应 "):
				st = "离线"
			}
			add(r.IP, st, h.Time, "", "", false)
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	scans, e := db.RecentScans(ctx, 20)
	if e != nil {
		return e
	}
	for _, scan := range scans {
		t, _ := time.Parse(time.RFC3339Nano, scan.Time)
		if !since.IsZero() && !t.After(since) {
			continue
		}
		r, e := db.Scan(ctx, scan.ID)
		if e != nil {
			return e
		}
		for _, host := range r.Hosts {
			add(host.Address, host.State, scan.Time, host.MAC, host.Serial, host.CameraConflict)
		}
	}
	if len(view.States) == 0 {
		return errors.New("没有可用的现场测量；请先扫描资产或重新采集健康基线")
	}
	return db.PutDocument(ctx, "handover-stage", stage, view)
}
func compare(a, b stageView) []Comparison {
	ips := map[string]bool{}
	for ip := range a.States {
		ips[ip] = true
	}
	for ip := range b.States {
		ips[ip] = true
	}
	out := []Comparison{}
	for ip := range ips {
		x, y := a.States[ip], b.States[ip]
		if x == "" {
			x = "未记录"
		}
		if y == "" {
			y = "未记录"
		}
		var status string
		switch {
		case a.Conflict[ip] || b.Conflict[ip] || a.MAC[ip] != "" && b.MAC[ip] != "" && a.MAC[ip] != b.MAC[ip] || a.Serial[ip] != "" && b.Serial[ip] != "" && a.Serial[ip] != b.Serial[ip]:
			status = identityWarning
		case y == "疑似休眠/抖动" || x == "疑似休眠/抖动":
			status = "响应不稳定，请复测"
		case y == "在线" && (x == "离线" || x == "未记录"):
			status = "离场有响应"
		case x == "在线" && y == "离线":
			status = "进场有响应，离场无响应"
		case x == "离线" && y == "离线":
			status = "两次均无响应"
		case x == "在线" && y == "在线":
			status = "两次均有响应"
		default:
			status = "记录不足，请复核"
		}
		out = append(out, Comparison{ip, x, y, status})
	}
	sort.Slice(out, func(i, j int) bool { return lessIP(out[i].IP, out[j].IP) })
	return out
}
func Collect(ctx context.Context, db *storage.Store, name, cidr string, extra ...*storage.Store) (Report, error) {
	r := Report{Project: safe(name), At: time.Now().UTC().Format(time.RFC3339Nano), Comparison: []Comparison{}}
	var err error
	r.Assets, err = assets(ctx, db)
	if err != nil {
		return r, err
	}
	if cidr == "" {
		for _, a := range r.Assets {
			ip, _ := netip.ParseAddr(a.IP)
			if ip.Is4() {
				cidr = netip.PrefixFrom(ip, 24).Masked().String()
				break
			}
		}
	}
	if cidr != "" {
		m, e := ipam.Read(ctx, db, cidr)
		if e != nil {
			return r, e
		}
		r.IPAM = m.Cells
		r.CIDR = m.CIDR
	}
	var a, b stageView
	for _, kv := range []struct {
		k string
		v *stageView
	}{{"entry", &a}, {"exit", &b}} {
		e := db.Document(ctx, "handover-stage", kv.k, kv.v)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return r, e
		}
	}
	r.EntryAt = a.At
	r.ExitAt = b.At
	entry, e1 := time.Parse(time.RFC3339Nano, a.At)
	exit, e2 := time.Parse(time.RFC3339Nano, b.At)
	if a.At == "" || b.At == "" {
		r.StageNote = "请分别保存进场和离场记录，再对比两次测量。"
	} else if e1 != nil || e2 != nil {
		r.StageNote = "基线时间无法核实，请重新保存进场和离场记录。"
	} else if !exit.After(entry) {
		r.StageNote = "进场记录已更新，请重新保存离场记录。"
	} else {
		r.Comparison = compare(a, b)
		r.StageNote = "按地址比较两次留存读数。无响应可能是禁 Ping，未记录不等于离线。"
	}
	r.Log, err = auditlog.List(ctx, db)
	if err != nil {
		return r, err
	}
	err = readMeasurements(ctx, db, &r)
	if err != nil {
		return r, err
	}
	if r.Board, err = db.Rectifications(ctx); err != nil {
		return r, err
	}
	if err = review(ctx, db, &r); err != nil {
		return r, err
	}
	ss := sheets(r)
	rows := make([][][]string, 0, len(ss))
	for _, s := range ss {
		rows = append(rows, s.rows)
	}
	data, err := json.Marshal(struct {
		Report Report
		Rows   [][][]string
	}{r, rows})
	if err != nil {
		return r, err
	}
	if err = checkVaults(ctx, data, sources(db, extra...)...); err != nil {
		return Report{}, err
	}
	return r, nil
}

// sources keeps each credential store once and ignores unconfigured catalogs.
func sources(db *storage.Store, extra ...*storage.Store) []*storage.Store {
	stores := []*storage.Store{db}
	seen := map[*storage.Store]bool{db: true}
	for _, s := range extra {
		if s != nil && !seen[s] {
			stores = append(stores, s)
			seen[s] = true
		}
	}
	return stores
}
func checkVaults(ctx context.Context, b []byte, stores ...*storage.Store) error {
	for _, db := range stores {
		if e := projectio.CheckVault(ctx, db, b); e != nil {
			return e
		}
	}
	return nil
}
