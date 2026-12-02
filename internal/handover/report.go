// Package handover builds customer-facing documents from selected project observations.
package handover

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"netpulse/internal/auditlog"
	"netpulse/internal/baseline"
	"netpulse/internal/ipam"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
)

type Asset struct {
	Serial string `json:"serial,omitempty"`
	Model  string `json:"model,omitempty"`
	Spot   string `json:"spot,omitempty"`
	ID     string `json:"id"`
	Name   string `json:"name"`
	IP     string `json:"ip"`
	MAC    string `json:"mac"`
	Port   string `json:"port"`
	Area   string `json:"area"`
	State  string `json:"state"`
}
type Comparison struct {
	IP     string `json:"ip"`
	Before string `json:"before"`
	After  string `json:"after"`
	Result string `json:"result"`
}
type Report struct {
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
		rows = append(rows, Asset{ID: fmt.Sprintf("NP-%X", id[:6]), Name: safe(name), IP: a.String(), MAC: safe(v.Last.MAC), Port: safe(note.Note), Area: safe(v.Area), State: state(v.Last.State), Serial: safe(v.Serial), Model: safe(v.Model), Spot: safe(v.Spot)})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].IP < rows[j].IP })
	return rows, nil
}

type stageView struct {
	At     string
	States map[string]string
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
	view := stageView{time.Now().UTC().Format(time.RFC3339Nano), map[string]string{}}
	dates := map[string]time.Time{}
	add := func(ip, status, at string) {
		if _, e := netip.ParseAddr(ip); e != nil {
			return
		}
		t, _ := time.Parse(time.RFC3339Nano, at)
		if !since.IsZero() && t.Before(since) {
			return
		}
		if x, ok := dates[ip]; ok && x.After(t) {
			return
		}
		dates[ip] = t
		view.States[ip] = state(status)
	}
	rows, e := db.Assets(ctx)
	if e != nil {
		return e
	}
	for _, a := range rows {
		add(a.Last.Address, a.Last.State, a.Seen)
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
			add(r.IP, st, h.Time)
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
		if !since.IsZero() && t.Before(since) {
			continue
		}
		r, e := db.Scan(ctx, scan.ID)
		if e != nil {
			return e
		}
		for _, host := range r.Hosts {
			add(host.Address, host.State, scan.Time)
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
		case y == "在线" && (x == "离线" || x == "未记录"):
			status = "新增上线"
		case x == "在线" && y == "离线":
			status = "动工后新增离线"
		case x == "离线":
			status = "进场前已离线"
		case x == "在线" && y == "在线":
			status = "保持在线"
		default:
			status = "记录不足，请复核"
		}
		out = append(out, Comparison{ip, x, y, status})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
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
	if a.At == "" || b.At == "" {
		r.StageNote = "请分别保存进场和离场记录，再对比两次测量。"
	} else if a.At > b.At {
		r.StageNote = "进场记录已更新，请重新保存离场记录。"
	} else {
		r.Comparison = compare(a, b)
		r.StageNote = "对比基于保存时已有的测量；未记录的设备需复核。"
	}
	r.Log, err = auditlog.List(ctx, db)
	if err != nil {
		return r, err
	}
	err = readMeasurements(ctx, db, &r)
	if err != nil {
		return r, err
	}
	ss := sheets(r)
	data, err := json.Marshal(struct {
		Report Report
		Rows   [][][]string
	}{r, [][][]string{ss[0].rows, ss[1].rows, ss[2].rows, ss[3].rows}})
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
