package handover

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"image"
	_ "image/jpeg"
	"image/png"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"strings"
)

func fingerprint(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
func acceptance(r Report) []byte {
	var b strings.Builder
	b.WriteString(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>工程交付验收单</title><style>@page{size:A4;margin:14mm}body{font:14px sans-serif;color:#182b35}table{border-collapse:collapse;width:100%}td,th{border:1px solid #adbcc4;padding:5px;word-break:break-word}th{background:#e4f2ef}tr{break-inside:avoid}footer{font:11px monospace;overflow-wrap:anywhere}</style><h1>工程交付验收单</h1>`)
	esc := func(s string) string { return html.EscapeString(safe(s)) }
	fmt.Fprintf(&b, "<p>现场 %s · 生成时间 %s</p>", esc(r.Project), esc(r.At))
	table := func(title string, rows [][]string) {
		b.WriteString("<h2>" + esc(title) + "</h2><table>")
		for i, row := range rows {
			tag := "td"
			if i == 0 {
				tag = "th"
			}
			b.WriteString("<tr>")
			for _, v := range row {
				fmt.Fprintf(&b, "<%s>%s</%s>", tag, esc(v), tag)
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</table>")
	}
	table("资产与点位", sheets(r)[0].rows)
	b.WriteString("<p>" + esc(r.StageNote) + "</p>")
	rows := [][]string{{"IP", "进场 " + r.EntryAt, "离场 " + r.ExitAt, "结果"}}
	for _, v := range r.Comparison {
		rows = append(rows, []string{v.IP, v.Before, v.After, v.Result})
	}
	table("进离场对比", rows)
	rows = [][]string{{"时间", "操作", "结果"}}
	for _, v := range r.Log {
		s := "失败"
		if v.OK {
			s = "成功"
		}
		rows = append(rows, []string{v.At, v.Summary, s})
	}
	table("最近操作流水", rows)
	hash := fingerprint([]byte(b.String()))
	b.WriteString("<footer>正文 SHA-256（本页开头到 footer 标签之前的 UTF-8 字节） " + hash + "</footer></html>")
	return []byte(b.String())
}
func picture(raw string) ([]byte, error) {
	x, p, ok := strings.Cut(raw, ",")
	if !ok || (x != "data:image/png;base64" && x != "data:image/jpeg;base64") || len(p) > 24<<20 {
		return nil, errors.New("底图格式或大小不合适")
	}
	data, e := base64.StdEncoding.DecodeString(p)
	if e != nil {
		return nil, e
	}
	cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
	if e != nil || int64(cfg.Width)*int64(cfg.Height) > 16_000_000 {
		return nil, errors.New("底图不能解码或像素过多")
	}
	im, _, e := image.Decode(bytes.NewReader(data))
	if e != nil {
		return nil, e
	}
	var b bytes.Buffer
	e = png.Encode(&b, im)
	return b.Bytes(), e
}
func Archive(ctx context.Context, db *storage.Store, name, cidr, path string, extra ...*storage.Store) error {
	files := map[string][]byte{}
	catalogs := sources(db, extra...)[1:]
	e := db.ReadSnapshot(ctx, func(s *storage.Store) error {
		r, e := Collect(ctx, s, name, cidr, catalogs...)
		if e != nil {
			return e
		}
		ss := sheets(r)
		if files["工程台账.xlsx"], e = workbook(ss); e != nil {
			return e
		}
		if files["点位标签.csv"], e = Labels(r); e != nil {
			return e
		}
		files["A4验收单.html"] = acceptance(r)
		var m topology.Map
		if e = s.Document(ctx, "topology", "map", &m); e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if m.Photo != "" {
			files["现场底图.png"], e = picture(m.Photo)
			if e != nil {
				return e
			}
		}
		if m.CAD != nil {
			if e = m.Validate(); e != nil {
				return e
			}
			for i := range m.CAD.Shapes {
				m.CAD.Shapes[i].Text = safe(m.CAD.Shapes[i].Text)
				m.CAD.Shapes[i].Layer = safe(m.CAD.Shapes[i].Layer)
			}
			data, e := json.Marshal(m.CAD)
			if e != nil {
				return e
			}
			if e = checkVaults(ctx, data, sources(s, catalogs...)...); e != nil {
				return e
			}
			files["现场矢量底图.json"] = data
			files["现场底图.dxf"] = drawingDXF(m.CAD)
		}
		if len(m.Pins) > 0 {
			if e = m.Validate(); e != nil {
				return e
			}
			for i := range m.Pins {
				m.Pins[i].Label = safe(m.Pins[i].Label)
			}
			data, e := json.Marshal(m.Pins)
			if e != nil {
				return e
			}
			if e = checkVaults(ctx, data, sources(s, catalogs...)...); e != nil {
				return e
			}
			files["设备标点.json"] = data
		}
		var mosaic string
		if e = s.Document(ctx, "handover-images", "mosaic", &mosaic); e != nil && !errors.Is(e, sql.ErrNoRows) {
			return e
		}
		if mosaic != "" {
			files["验收拼图.png"], e = picture(mosaic)
			if e != nil {
				return e
			}
		}
		hashes := map[string]string{}
		for k, b := range files {
			hashes[k] = fingerprint(b)
		}
		canonical, e := json.Marshal(hashes)
		if e != nil {
			return e
		}
		files["校验摘要.json"], e = json.MarshalIndent(struct {
			Version     int               `json:"version"`
			At          string            `json:"at"`
			Assets      int               `json:"assets"`
			Files       map[string]string `json:"files"`
			Fingerprint string            `json:"sha256"`
			Scope       string            `json:"scope"`
		}{1, r.At, len(r.Assets), hashes, fingerprint(canonical), "sha256 计算 files 对象按文件名排序、紧凑编码的 UTF-8 JSON。请从独立渠道保留校验值。"}, "", "  ")
		return e
	})
	if e != nil {
		return e
	}
	b, e := zipped(files)
	if e != nil {
		return e
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	return projectio.Write(path, b)
}
