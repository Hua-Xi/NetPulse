// SPDX-License-Identifier: GPL-3.0-only
package handover

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/netip"
	"netpulse/internal/rectify"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"sort"
	"strings"
	"time"
)

// A finding describes a gap in the evidence, never an automated sign-off.
type Finding struct {
	IP     string `json:"ip"`
	Issue  string `json:"issue"`
	Action string `json:"action"`
}
type Review struct {
	Findings      []Finding `json:"findings"`
	HasContent    bool      `json:"hasContent"`
	SwitchRecords int       `json:"switchRecords"`
	VideoRecords  int       `json:"videoRecords"`
	HasMap        bool      `json:"hasMap"`
	HasMosaic     bool      `json:"hasMosaic"`
	AddressNotes  int       `json:"addressNotes"`
	HasComparison bool      `json:"hasComparison"`
}

func lessIP(x, y string) bool {
	a, err := netip.ParseAddr(x)
	b, e := netip.ParseAddr(y)
	if err != nil || e != nil {
		return x < y
	}
	return a.Less(b)
}
func review(ctx context.Context, db *storage.Store, r *Report) error {
	var m topology.Map
	if e := db.Document(ctx, "topology", "map", &m); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	var mosaic string
	if e := db.Document(ctx, "handover-images", "mosaic", &mosaic); e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	v := Review{HasMap: m.Photo != "" || m.CAD != nil || len(m.Pins) > 0, HasMosaic: mosaic != "",
		SwitchRecords: len(r.SwitchRows), VideoRecords: len(r.CameraRows), HasComparison: len(r.Comparison) > 0, Findings: []Finding{}}
	byIP := map[string]int{}
	names := map[string]bool{}
	for _, a := range r.Assets {
		byIP[a.IP]++
		if strings.TrimSpace(a.Name) == "" && strings.TrimSpace(a.Spot) == "" {
			names[a.IP] = true
		}
	}
	identity := map[string]string{}
	for _, cell := range r.IPAM {
		if cell.Reserved || strings.TrimSpace(cell.Note.Note) != "" {
			v.AddressNotes++
		}
		if cell.Status == "conflict" {
			identity[cell.IP] = "地址与设备身份不一致"
		}
	}
	for ip, n := range byIP {
		if n > 1 && identity[ip] == "" {
			identity[ip] = "同一地址有多条台账"
		}
	}
	add := func(ip, issue, action string) { v.Findings = append(v.Findings, Finding{ip, issue, action}) }
	after := map[string]string{}
	for _, c := range r.Comparison {
		after[c.IP] = readingLabel(c.After)
		switch {
		case c.Result == identityWarning:
			identity[c.IP] = identityWarning
		case c.After == "疑似休眠/抖动":
			add(c.IP, "离场响应不稳定", "检查供电和接头，间隔几分钟再测")
		case c.Before == "在线" && c.After == "离线":
			add(c.IP, "进场有响应，离场无响应", "核对供电、上联和管理端口，再单独复测")
		case (c.After == "未记录" || c.After == "未确认") && (c.Before == "在线" || byIP[c.IP] > 0):
			add(c.IP, "缺少离场读数", "在相同网段复测后重新保存离场基线")
		case c.After == "离线" && byIP[c.IP] > 0:
			add(c.IP, "台账设备离场无响应", "核对现场是否已拆机或更改地址")
		}
	}
	// Keep the inventory observation. A response on a reused address cannot
	// prove that the equipment in a ledger row is the equipment now answering.
	for i := range r.Assets {
		asset := &r.Assets[i]
		switch {
		case identity[asset.IP] != "":
			asset.ExitReading = "身份待核对"
		case !v.HasComparison:
			asset.ExitReading = "无有效基线"
		case after[asset.IP] == "":
			asset.ExitReading = "未记录"
		default:
			asset.ExitReading = after[asset.IP]
		}
	}
	for ip, why := range identity {
		add(ip, why, "核对 MAC、序列号和所在网段，排除换机或历史记录")
	}
	for ip := range names {
		add(ip, "缺少点位名称", "在资产台账补上安装位置，便于交接和复测")
	}
	sort.SliceStable(v.Findings, func(i, j int) bool { return lessIP(v.Findings[i].IP, v.Findings[j].IP) })
	v.HasContent = len(r.Assets) > 0 || v.HasComparison || v.HasMap || v.HasMosaic || v.AddressNotes > 0 ||
		v.SwitchRecords+v.VideoRecords > 0 || len(r.Board.Items) > 0 || len(r.Log) > 0
	r.Review = v
	return nil
}
func ChangeRectifications(ctx context.Context, db *storage.Store, edit rectify.Edit, extra ...*storage.Store) (rectify.Board, error) {
	if !edit.Remove {
		var payload any = edit.Item
		if edit.Transfer != "" {
			f, err := rectify.ParseFile(edit.Transfer)
			if err != nil {
				return rectify.Board{}, err
			}
			payload = f
		}
		b, e := json.Marshal(payload)
		if e != nil {
			return rectify.Board{}, e
		}
		if e = checkVaults(ctx, b, sources(db, extra...)...); e != nil {
			return rectify.Board{}, e
		}
	}
	return db.ChangeRectifications(ctx, edit)
}
func readingLabel(s string) string {
	switch s {
	case "在线":
		return "有响应"
	case "离线":
		return "无响应"
	case "疑似休眠/抖动":
		return "响应不稳定"
	default:
		return "未记录"
	}
}

// Display dates in the exporter's local zone. The original instants remain in
// the data store, the archive manifest, and the portable issue file.
func fieldTime(s string) string {
	if s == "" {
		return "尚未保存"
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return "时间待核对"
	}
	return t.Local().Format("2006-01-02 15:04:05 -07:00")
}
func reviewRows(r Report) [][]string {
	result := [][]string{{"地址", "待核对事项", "下一步建议"}}
	for _, f := range r.Review.Findings {
		result = append(result, []string{f.IP, f.Issue, f.Action})
	}
	return result
}
func issueRows(r Report) [][]string {
	result := [][]string{{"点位", "问题", "负责人", "状态", "处理与复测说明", "登记时间", "更新时间"}}
	for _, item := range r.Board.Items {
		result = append(result, []string{item.Place, item.Issue, item.Owner, item.Label(), item.Proof, fieldTime(item.CreatedAt), fieldTime(item.UpdatedAt)})
	}
	return result
}
