package handover

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type sheet struct {
	name   string
	rows   [][]string
	widths []int
}

func sheets(r Report) []sheet {
	a := sheet{"资产与点位台账", [][]string{{"资产编号", "点位名", "IP", "MAC", "所属区域", "端口备注", "台账留存状态", "完整序列号", "型号", "点位备注", "台账记录时间", "离场地址读数"}}, []int{20, 28, 20, 23, 20, 36, 19, 42, 25, 36, 31, 22}}
	b := sheet{"IPAM 254格分配", [][]string{{"末位", "地址", "分配状态", "MAC", "点位名", "备注"}}, []int{10, 20, 18, 23, 24, 40}}
	c := sheet{"交换机端口与光衰PoE", [][]string{{"交换机 IP", "测量时间", "类别", "端口或索引", "指标", "读数"}}, []int{20, 28, 18, 25, 25, 28}}
	d := sheet{"监控RTSP与NVR体检", [][]string{{"设备 IP", "测量时间", "类别", "通道或硬盘", "状态", "测量结果"}}, []int{20, 28, 16, 28, 16, 45}}
	for _, v := range r.Assets {
		a.rows = append(a.rows, []string{v.ID, v.Name, v.IP, v.MAC, v.Area, v.Port, v.State, v.Serial, v.Model, v.Spot, fieldTime(v.SeenAt), v.ExitReading})
	}
	states := map[string]string{"local": "本机", "neighbor": "邻居缓存待核实", "online": "扫描时在线", "gateway": "网关", "historical": "历史占用", "conflict": "地址冲突", "reserved": "已预留", "free": "待查占用"}
	for i := 1; i <= 254; i++ {
		row := []string{strconv.Itoa(i), "", "未选择网段", "", "", ""}
		if i <= len(r.IPAM) {
			v := r.IPAM[i-1]
			row = []string{strconv.Itoa(i), v.IP, states[v.Status], v.MAC, v.Name, v.Note.Note}
		}
		b.rows = append(b.rows, row)
	}
	c.rows = append(c.rows, r.SwitchRows...)
	d.rows = append(d.rows, r.CameraRows...)
	comparison := sheet{"进离场对比", [][]string{{"地址", "进场基线保存时间", "进场地址读数", "离场基线保存时间", "离场地址读数", "对比说明"}}, []int{23, 31, 20, 31, 20, 44}}
	for _, v := range r.Comparison {
		comparison.rows = append(comparison.rows, []string{v.IP, fieldTime(r.EntryAt), readingLabel(v.Before), fieldTime(r.ExitAt), readingLabel(v.After), v.Result})
	}
	if len(r.Comparison) == 0 && r.StageNote != "" {
		comparison.rows = append(comparison.rows, []string{"", fieldTime(r.EntryAt), "", fieldTime(r.ExitAt), "", r.StageNote})
	}
	return []sheet{a, b, c, d, {"交付前核对", reviewRows(r), []int{23, 35, 58}}, {"整改与复测", issueRows(r), []int{24, 42, 16, 16, 55, 31, 31}}, comparison}
}
func Labels(r Report) ([]byte, error) {
	rows := [][]string{{"点位名", "IP", "MAC", "端口备注", "资产编号", "完整序列号", "型号", "点位备注"}}
	for _, v := range r.Assets {
		rows = append(rows, []string{v.Name, v.IP, v.MAC, v.Port, v.ID, v.Serial, v.Model, v.Spot})
	}
	return csvRows(rows)
}
func csvRows(rows [][]string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	w.UseCRLF = true
	for _, row := range rows {
		for i, v := range row {
			s := safe(v)
			if p := strings.TrimSpace(s); p != "" && strings.ContainsRune("=+-@", rune(p[0])) {
				s = "'" + s
			}
			row[i] = s
		}
		if e := w.Write(row); e != nil {
			return nil, e
		}
	}
	w.Flush()
	return b.Bytes(), w.Error()
}
func zipped(files map[string][]byte) ([]byte, error) {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	keys := make([]string, 0, len(files))
	for k := range files {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w, e := z.Create(k)
		if e != nil {
			return nil, e
		}
		if _, e = w.Write(files[k]); e != nil {
			return nil, e
		}
	}
	if e := z.Close(); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

const mainNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
const relNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
const pkgNS = "http://schemas.openxmlformats.org/package/2006/relationships"

func escaped(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func workbook(ss []sheet) ([]byte, error) {
	files := map[string][]byte{}
	put := func(k, s string) { files[k] = []byte(xml.Header + s) }
	rel := func(id int, typ, target string) string {
		return fmt.Sprintf(`<Relationship Id="rId%d" Type="%s/%s" Target="%s"/>`, id, relNS, typ, target)
	}
	wrap := func(s string) string { return `<Relationships xmlns="` + pkgNS + `">` + s + "</Relationships>" }
	put("_rels/.rels", wrap(rel(1, "officeDocument", "xl/workbook.xml")))
	var content, book, links strings.Builder
	content.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>`)
	override := func(name, kind string) {
		fmt.Fprintf(&content, `<Override PartName="/xl/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.%s+xml"/>`, name, kind)
	}
	override("workbook.xml", "sheet.main")
	override("styles.xml", "styles")
	override("sharedStrings.xml", "sharedStrings")
	fmt.Fprintf(&book, `<workbook xmlns="%s" xmlns:r="%s"><sheets>`, mainNS, relNS)
	ids := map[string]int{}
	words := []string{}
	count := 0
	for i, s := range ss {
		n := i + 1
		fn := fmt.Sprintf("worksheets/sheet%d.xml", n)
		override(fn, "worksheet")
		links.WriteString(rel(n, "worksheet", fn))
		fmt.Fprintf(&book, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escaped(s.name), n, n)
		var doc strings.Builder
		fmt.Fprintf(&doc, `<worksheet xmlns="%s"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><cols>`, mainNS)
		for j, w := range s.widths {
			fmt.Fprintf(&doc, `<col min="%d" max="%d" width="%d" customWidth="1"/>`, j+1, j+1, w)
		}
		doc.WriteString("</cols><sheetData>")
		for j, row := range s.rows {
			fmt.Fprintf(&doc, `<row r="%d">`, j+1)
			for k, input := range row {
				v := safe(input)
				if j > 0 && ((i == 1 && k == 0) || (i == 2 && k == 5)) {
					if value, e := strconv.ParseFloat(v, 64); e == nil && !math.IsNaN(value) && !math.IsInf(value, 0) {
						fmt.Fprintf(&doc, `<c r="%c%d"><v>%s</v></c>`, 'A'+k, j+1, strconv.FormatFloat(value, 'g', -1, 64))
						continue
					}
				}
				id, ok := ids[v]
				if !ok {
					id = len(words)
					words = append(words, v)
					ids[v] = id
				}
				style := 0
				if j == 0 {
					style = 1
				}
				fmt.Fprintf(&doc, `<c r="%c%d" t="s" s="%d"><v>%d</v></c>`, 'A'+k, j+1, style, id)
				count++
			}
			doc.WriteString("</row>")
		}
		fmt.Fprintf(&doc, `</sheetData><autoFilter ref="A1:%c%d"/></worksheet>`, 'A'+len(s.widths)-1, len(s.rows))
		put("xl/"+fn, doc.String())
	}
	book.WriteString("</sheets></workbook>")
	put("xl/workbook.xml", book.String())
	content.WriteString("</Types>")
	put("[Content_Types].xml", content.String())
	put("xl/_rels/workbook.xml.rels", wrap(links.String()+rel(len(ss)+1, "styles", "styles.xml")+rel(len(ss)+2, "sharedStrings", "sharedStrings.xml")))
	var text strings.Builder
	fmt.Fprintf(&text, `<sst xmlns="%s" count="%d" uniqueCount="%d">`, mainNS, count, len(words))
	for _, w := range words {
		text.WriteString(`<si><t xml:space="preserve">` + escaped(w) + "</t></si>")
	}
	text.WriteString("</sst>")
	put("xl/sharedStrings.xml", text.String())
	put("xl/styles.xml", `<styleSheet xmlns="`+mainNS+`"><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><color rgb="FFFFFFFF"/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill><fill><patternFill patternType="solid"><fgColor rgb="FF165C58"/><bgColor indexed="64"/></patternFill></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs><cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFill="1" applyFont="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`)
	return zipped(files)
}
