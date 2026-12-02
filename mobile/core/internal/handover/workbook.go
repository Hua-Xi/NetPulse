// The Open XML writer is shared with desktop NetPulse handover/xlsx.go.
package handover

import (
	"archive/zip"
	"bytes"

	"encoding/xml"
	"fmt"

	"sort"

	"strings"
)

type sheet struct {
	name   string
	rows   [][]string
	widths []int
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
				v := input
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
