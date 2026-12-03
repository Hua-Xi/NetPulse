// SPDX-License-Identifier: GPL-3.0-only

package roster

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
)

func xlsxXML(z *zip.Reader, name string, out any) error {
	f, err := z.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit {
		return errors.New("Excel 工作表解压后超过 8 MiB")
	}
	return xml.Unmarshal(data, out)
}

type excelText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t excelText) String() string {
	var b strings.Builder
	b.WriteString(t.Text)
	for _, r := range t.Runs {
		b.WriteString(r.Text)
	}
	return b.String()
}

// FirstExcelColumn reads column A of the first worksheet. It preserves typed
// string cells (including leading zeroes) and uses cached values for formulas.
func FirstExcelColumn(data []byte) (string, error) {
	if len(data) == 0 || len(data) > 4<<20 {
		return "", errors.New("请选择不超过 4 MiB 的 .xlsx 文件")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", errors.New("无法读取 .xlsx 文件")
	}
	var book struct {
		Sheets []struct {
			ID string `xml:"id,attr"`
		} `xml:"sheets>sheet"`
	}
	if err = xlsxXML(z, "xl/workbook.xml", &book); err != nil || len(book.Sheets) == 0 {
		return "", errors.New("Excel 文件没有工作表")
	}
	var rel struct {
		Entries []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
			Mode   string `xml:"TargetMode,attr"`
		} `xml:"Relationship"`
	}
	if err = xlsxXML(z, "xl/_rels/workbook.xml.rels", &rel); err != nil {
		return "", errors.New("无法定位 Excel 首张工作表")
	}
	sheetPath := ""
	for _, entry := range rel.Entries {
		if entry.ID != book.Sheets[0].ID || entry.Mode != "" {
			continue
		}
		if strings.HasPrefix(entry.Target, "/") {
			sheetPath = path.Clean(strings.TrimPrefix(entry.Target, "/"))
		} else {
			sheetPath = path.Join("xl", entry.Target)
		}
		break
	}
	if !strings.HasPrefix(sheetPath, "xl/worksheets/") {
		return "", errors.New("Excel 首张工作表路径无效")
	}
	var sheet struct {
		Rows []struct {
			Cells []struct {
				Ref    string    `xml:"r,attr"`
				Kind   string    `xml:"t,attr"`
				Value  string    `xml:"v"`
				Inline excelText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err = xlsxXML(z, sheetPath, &sheet); err != nil {
		return "", errors.New("无法读取 Excel 首张工作表")
	}
	var shared struct {
		Items []excelText `xml:"si"`
	}
	loadedShared := false
	rows := make([]string, 0, min(len(sheet.Rows), 1000))
	for _, row := range sheet.Rows {
		for _, cell := range row.Cells {
			if len(cell.Ref) < 2 || cell.Ref[0] != 'A' || cell.Ref[1] < '0' || cell.Ref[1] > '9' {
				continue
			}
			value := cell.Value
			switch cell.Kind {
			case "inlineStr":
				value = cell.Inline.String()
			case "s":
				if !loadedShared {
					if err = xlsxXML(z, "xl/sharedStrings.xml", &shared); err != nil {
						return "", errors.New("Excel 共享文本无法读取")
					}
					loadedShared = true
				}
				index, e := strconv.Atoi(value)
				if e != nil || index < 0 || index >= len(shared.Items) {
					return "", errors.New("Excel 共享文本索引无效")
				}
				value = shared.Items[index].String()
			case "b", "e":
				return "", errors.New("请将 A 列点位标识保存为文本")
			}
			value = strings.TrimSpace(value)
			if value == "" {
				break
			}
			if strings.ContainsAny(value, "\r\n\t,") {
				return "", errors.New("A 列每格只接受一个 IP、序列号或点位名")
			}
			rows = append(rows, value)
			if len(rows) > 1000 {
				return "", errors.New("Excel A 列最多导入 1000 个点位")
			}
			break
		}
	}
	if len(rows) == 0 {
		return "", errors.New("Excel 首张工作表的 A 列没有有效条目")
	}
	return strings.Join(rows, "\n"), nil
}
