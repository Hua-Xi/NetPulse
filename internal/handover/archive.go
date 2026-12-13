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
	b.WriteString(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>工程交付验收单</title><style>
@page{size:A4;margin:14mm}
*{box-sizing:border-box}body{max-width:1100px;margin:auto;padding:30px;font:14px/1.65 "Microsoft YaHei",sans-serif;color:#19344a;overflow-wrap:anywhere}
header{padding:14px 0;border-top:5px solid #047971;border-bottom:1px solid #98b5bb}header p,h1{margin:4px 0}
small{font-size:12px;color:#426277;letter-spacing:.12em}h1{font-size:26px;line-height:1.3}h2{font-size:17px;margin:20px 0 7px;break-after:avoid}
.metrics{display:flex;border:1px solid #a9c4c6;margin:18px 0 12px}.metrics div{flex:1;padding:10px 14px}.metrics div+div{border-left:1px solid #a9c4c6}.metrics b{display:block;font-size:24px;line-height:1.3;color:#08655f}
p{margin:6px 0}.note{padding:12px;border-left:3px solid #137872;background:#eff7f6}.sign{margin:20px 0;border:1px solid #a6bac2;padding:14px;break-inside:avoid}.line{height:30px;border-bottom:1px solid #abc}.sign p:last-child{margin-top:25px}
table{border-collapse:collapse;width:100%;font-size:12px;line-height:1.5}td,th{border:1px solid #adbcc4;padding:6px;word-break:break-word;text-align:left}th{background:#e4f2ef}tr{break-inside:avoid}footer{font:10px monospace;margin:24px 0 0;overflow-wrap:anywhere}
.issues{table-layout:fixed}.issues td,.issues th{vertical-align:top}.issues th,.issues td:nth-child(4){white-space:nowrap}.stamp{display:block;margin-top:5px;color:#425e71;font-size:92%;font-variant-numeric:tabular-nums}
@media screen and (max-width:760px){body{padding:12px}.details{overflow-x:auto}.details table{min-width:690px}.metrics{flex-wrap:wrap}.metrics div{padding:6px;min-width:90px}}
@media print{body{padding:0;font-size:12px}table{font-size:10px}td,th{padding:4px}.metrics div{padding:8px}.details{break-before:page}thead{display:table-header-group}}
</style><header><small>NETPULSE　/　现场交付</small><h1>工程交付验收单</h1>`)
	esc := func(s string) string { return html.EscapeString(safe(s)) }
	fmt.Fprintf(&b, "<p>现场　%s</p><p>生成时间　%s</p></header>", esc(r.Project), esc(fieldTime(r.At)))
	todo, waiting, done := 0, 0, 0
	for _, i := range r.Board.Items {
		switch i.Stage {
		case "done":
			done++
		case "retest":
			waiting++
		default:
			todo++
		}
	}
	fmt.Fprintf(&b, `<div class="metrics"><div><b>%d</b>台账点位</div><div><b>%d</b>待核对项</div><div><b>%d</b>待处理</div><div><b>%d</b>待复测</div><div><b>%d</b>已复测通过</div></div>`, len(r.Assets), len(r.Review.Findings), todo, waiting, done)
	manifest := []string{}
	if r.Review.HasMap {
		manifest = append(manifest, "现场图或标点")
	}
	if r.Review.HasMosaic {
		manifest = append(manifest, "验收拼图")
	}
	if r.CIDR != "" {
		manifest = append(manifest, "地址分配 "+r.CIDR)
	}
	fmt.Fprintf(&b, "<h2>本次交付范围</h2><p>交换机读数 %d 条 · 监控读数 %d 条</p>", len(r.SwitchRows), len(r.CameraRows))
	if len(manifest) > 0 {
		fmt.Fprintf(&b, "<p>%s</p>", esc(strings.Join(manifest, " · ")))
	}
	fmt.Fprintf(&b, "<p>进场 %s　离场 %s</p><p>%s</p>", esc(fieldTime(r.EntryAt)), esc(fieldTime(r.ExitAt)), esc(r.StageNote))
	b.WriteString(`<p class="note">台账反映留存记录，不能证明设备此刻在线。待核对项来自已有读数，整改状态由现场人员填写，两者可能涉及同一问题。缺少记录的项目仍需核实，最终结论由双方确认。</p>
    <div class="sign"><strong>现场确认</strong><p>□ 验收通过　　 □ 整改后复验　　 □ 仅确认收到材料</p><p>例外事项、整改期限及约定</p><div class="line"></div><div class="line"></div><p>交付人 ______________　 接收人 ______________　 日期 ______________</p></div>
    <div class="details">`)
	table := func(title string, rows [][]string) {
		if len(rows) < 2 {
			return
		}
		b.WriteString("<h2>" + esc(title) + "</h2><table><thead>")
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
			if i == 0 {
				b.WriteString("</thead><tbody>")
			}
		}
		b.WriteString("</tbody></table>")
	}
	table("交付前核对", reviewRows(r))
	// Keep both instants next to their respective notes. The wider XLSX and CSV
	// retain the original seven-column layout for sorting and filtering.
	if len(r.Board.Items) > 0 {
		b.WriteString(`<h2>整改与复测记录</h2><table class="issues"><colgroup><col style="width:16%"><col style="width:29%"><col style="width:11%"><col style="width:12%"><col style="width:32%"></colgroup><thead><tr><th>点位</th><th>问题</th><th>负责人</th><th>状态</th><th>处理与复测说明</th></tr></thead><tbody>`)
		for _, item := range r.Board.Items {
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s<span class="stamp">登记时间 %s</span></td><td>%s</td><td>%s</td><td>%s<span class="stamp">更新时间 %s</span></td></tr>`,
				esc(item.Place), esc(item.Issue), esc(fieldTime(item.CreatedAt)), esc(item.Owner), esc(item.Label()), esc(item.Proof), esc(fieldTime(item.UpdatedAt)))
		}
		b.WriteString("</tbody></table>")
	}
	assets := [][]string{{"资产编号 / 点位", "地址 / MAC", "区域 / 端口 / 备注", "型号 / 序列号", "台账留存状态与时间", "离场地址读数"}}
	join := func(values ...string) string {
		var parts []string
		for _, v := range values {
			if v != "" {
				parts = append(parts, v)
			}
		}
		return strings.Join(parts, " · ")
	}
	for _, item := range r.Assets {
		assets = append(assets, []string{join(item.ID, item.Name), join(item.IP, item.MAC), join(item.Area, item.Port, item.Spot), join(item.Model, item.Serial), join(item.State, fieldTime(item.SeenAt)), item.ExitReading})
	}
	table("资产与点位（留存状态）", assets)
	b.WriteString("<p>" + esc(r.StageNote) + "</p>")
	rows := [][]string{{"IP", "进场地址读数", "离场地址读数", "结果"}}
	for _, v := range r.Comparison {
		rows = append(rows, []string{v.IP, readingLabel(v.Before), readingLabel(v.After), v.Result})
	}
	table("进离场对比", rows)
	rows = [][]string{{"时间", "操作", "结果"}}
	for _, v := range r.Log {
		s := "失败"
		if v.OK {
			s = "成功"
		}
		rows = append(rows, []string{fieldTime(v.At), v.Summary, s})
	}
	table("最近操作流水", rows)
	b.WriteString("</div>")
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
		if files["待核对清单.csv"], e = csvRows(reviewRows(r)); e != nil {
			return e
		}
		if files["整改与复测.csv"], e = csvRows(issueRows(r)); e != nil {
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
