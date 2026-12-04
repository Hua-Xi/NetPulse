// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const MaxPlatformBytes = 8 << 20
const maxRows = 20000

type PlatformRow struct{ IP, Name, Model, Serial, Kind, Recorder, Server string }
type Discrepancy struct{ IP, Name, Serial, Issue, Actual string }
type PlatformAudit struct {
	Count int
	Rows  []Discrepancy
}

var headers = [][]string{{"通道ip", "设备ip", "ipv4", "ip地址", "ip", "ipaddress", "deviceip", "channelip", "ip地址(ipv4)"}, {"点位名称", "设备名称", "通道名称", "名称", "name", "devicename", "channelname", "locationname"}, {"设备型号", "型号", "model", "devicemodel"}, {"设备序列号", "序列号", "serial", "serialnumber", "sn"}, {"设备类型", "类型", "devicetype", "type"}, {"所属录像机", "录像机ip", "nvr", "recorder"}, {"所属平台", "平台ip", "platform", "server"}}

func column(raw string) int {
	s := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff")))
	s = strings.NewReplacer(" ", "", "_", "", "地址（ipv4）", "ip").Replace(s)
	for i, opts := range headers {
		for _, k := range opts {
			if s == k {
				return i
			}
		}
	}
	for i, opts := range headers {
		for _, k := range opts {
			if len([]rune(k)) >= 3 && (strings.HasPrefix(s, k+"(") || strings.HasPrefix(s, k+"（")) {
				return i
			}
		}
	}
	return -1
}
func ImportPlatform(data []byte) ([]PlatformRow, error) {
	if len(data) == 0 || len(data) > MaxPlatformBytes {
		return nil, errors.New("请选择不超过 8 MiB 的 CSV 或 XLSX 清单")
	}
	var rows []PlatformRow
	var mapping []int
	var scanned int
	add := func(line []string) error {
		scanned++
		if scanned > maxRows+20 || len(line) > 512 {
			return errors.New("清单超过 2 万行或 512 列")
		}
		if mapping == nil {
			if scanned > 20 {
				return errors.New("前 20 行未找到设备 IP 表头")
			}
			m := make([]int, len(line))
			for j, v := range line {
				m[j] = column(v)
			}
			if slices.Contains(m, 0) {
				mapping = m
			}
			return nil
		}
		var v [7]string
		for j, s := range line {
			if j < len(mapping) && mapping[j] >= 0 {
				v[mapping[j]] = strings.TrimSpace(s)
			}
		}
		if !PrivateIP(v[0]) {
			return nil
		}
		rows = append(rows, PlatformRow{v[0], v[1], v[2], v[3], v[4], v[5], v[6]})
		return nil
	}
	if bytes.HasPrefix(data, []byte("PK")) {
		if e := sheetRows(data, add); e != nil {
			return nil, e
		}
	} else {
		if !utf8.Valid(data) {
			var e error
			data, e = simplifiedchinese.GBK.NewDecoder().Bytes(data)
			if e != nil {
				return nil, e
			}
		}
		// Bound the field-index arrays before csv.Reader allocates them for one record.
		quoted, columns := false, 1
		for _, ch := range data {
			switch ch {
			case '"':
				quoted = !quoted
			case ',':
				if !quoted {
					columns++
					if columns > 512 {
						return nil, errors.New("CSV 超过 512 列")
					}
				}
			case '\n':
				if !quoted {
					columns = 1
				}
			}
		}
		r := csv.NewReader(bytes.NewReader(data))
		r.FieldsPerRecord = -1
		for {
			row, e := r.Read()
			if e == io.EOF {
				break
			}
			if e != nil {
				return nil, errors.New("CSV 引号或列格式无效")
			}
			if e = add(row); e != nil {
				return nil, e
			}
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("没有可识别的局域网 IPv4 设备行")
	}
	return rows, nil
}

type rich struct {
	Plain string `xml:"t"`
	Runs  []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (r rich) text() string {
	var s strings.Builder
	s.WriteString(r.Plain)
	for _, v := range r.Runs {
		s.WriteString(v.Text)
	}
	return s.String()
}
func sheetRows(data []byte, add func([]string) error) error {
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return e
	}
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[f.Name] = f
	}
	remaining := int64(32 << 20)
	read := func(name string) ([]byte, error) {
		f := files[name]
		if f == nil || f.UncompressedSize64 > uint64(remaining) {
			return nil, errors.New("XLSX 工作表缺失或解压超限")
		}
		r, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer r.Close()
		b, e := io.ReadAll(io.LimitReader(r, remaining+1))
		remaining -= int64(len(b))
		if remaining < 0 {
			return nil, errors.New("XLSX 解压超限")
		}
		return b, e
	}
	name := "xl/worksheets/sheet1.xml"
	if files["xl/workbook.xml"] != nil {
		var wb struct {
			Sheets []struct {
				ID string `xml:"id,attr"`
			} `xml:"sheets>sheet"`
		}
		b, e := read("xl/workbook.xml")
		if e != nil {
			return e
		}
		if xml.Unmarshal(b, &wb) != nil || len(wb.Sheets) == 0 {
			return errors.New("XLSX 没有可读工作表")
		}
		var rel struct {
			Rows []struct {
				ID     string `xml:"Id,attr"`
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		b, e = read("xl/_rels/workbook.xml.rels")
		if e != nil {
			return e
		}
		if e = xml.Unmarshal(b, &rel); e != nil {
			return e
		}
		name = ""
		for _, row := range rel.Rows {
			if row.ID == wb.Sheets[0].ID {
				if strings.HasPrefix(row.Target, "/") {
					name = strings.TrimPrefix(row.Target, "/")
				} else {
					name = path.Join("xl", row.Target)
				}
				break
			}
		}
	}
	var shared []string
	if files["xl/sharedStrings.xml"] != nil {
		b, e := read("xl/sharedStrings.xml")
		if e != nil {
			return e
		}
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			t, e := d.Token()
			if e == io.EOF {
				break
			}
			if e != nil {
				return e
			}
			if el, ok := t.(xml.StartElement); ok && el.Name.Local == "si" {
				if len(shared) >= 200000 {
					return errors.New("XLSX 共享文本超限")
				}
				var s rich
				if e = d.DecodeElement(&s, &el); e != nil {
					return e
				}
				shared = append(shared, s.text())
			}
		}
	}
	b, e := read(name)
	if e != nil {
		return e
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	var row []string
	for {
		t, e := d.Token()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return e
		}
		switch el := t.(type) {
		case xml.StartElement:
			if el.Name.Local == "row" {
				row = []string{}
			}
			if el.Name.Local != "c" || row == nil {
				continue
			}
			var cell struct {
				Ref    string `xml:"r,attr"`
				Type   string `xml:"t,attr"`
				V      string `xml:"v"`
				Inline rich   `xml:"is"`
			}
			if e = d.DecodeElement(&cell, &el); e != nil {
				return e
			}
			col := 0
			for _, ch := range cell.Ref {
				if ch < 'A' || ch > 'Z' {
					break
				}
				col = col*26 + int(ch-'A'+1)
				if col > 512 {
					return errors.New("XLSX 列数超限")
				}
			}
			if col == 0 {
				col = len(row) + 1
			}
			if col > 512 {
				return errors.New("XLSX 列数超限")
			}
			for len(row) < col {
				row = append(row, "")
			}
			s := cell.V
			switch cell.Type {
			case "s":
				i, e := strconv.Atoi(s)
				if e != nil || i < 0 || i >= len(shared) {
					return errors.New("XLSX 共享文本索引无效")
				}
				s = shared[i]
			case "inlineStr":
				s = cell.Inline.text()
			}
			row[col-1] = s
		case xml.EndElement:
			if el.Name.Local == "row" {
				if e = add(row); e != nil {
					return e
				}
				row = nil
			}
		}
	}
}

var ownerAddress = regexp.MustCompile(`\b(?:[0-9]{1,3}\.){3}[0-9]{1,3}\b`)

func comparePlatform(rows []PlatformRow, r *Result) PlatformAudit {
	a := PlatformAudit{Count: len(rows)}
	listed := map[string]bool{}
	live := map[string]ObservedDevice{}
	mounted := map[string][]string{}
	online := map[string]bool{}
	servers := map[string][]string{}
	for _, d := range r.Observations {
		if cameraEvidence(d) || (!d.Conflict && PrivateIP(d.IP) && d.Kind == "录像机" && !slices.Contains(d.Open, 445) && !slices.Contains(d.Open, 9100) && !slices.Contains(d.Open, 3389)) {
			live[d.IP] = d
		}
	}
	for _, n := range r.Recorders {
		if n.Error != "" {
			continue
		}
		online[n.IP] = true
		for _, s := range n.Streams.Streams {
			if PrivateIP(s.IP) {
				if !slices.Contains(mounted[s.IP], n.IP) {
					mounted[s.IP] = append(mounted[s.IP], n.IP)
				}
				if slices.Contains(n.OnlineChannels, s.ID) {
					online[s.IP] = true
				}
			}
		}
		if n.Streams.Depth != nil {
			for _, p := range n.Streams.Depth.Platforms {
				if p.Host != "" && p.State == "启用" && p.Protocol != "萤石云" {
					servers[n.IP] = append(servers[n.IP], p.Host)
				}
			}
		}
	}
	for _, v := range rows {
		listed[v.IP] = true
		add := func(reason, actual string) {
			a.Rows = append(a.Rows, Discrepancy{v.IP, v.Name, v.Serial, reason, actual})
		}
		if _, found := live[v.IP]; !found && !online[v.IP] {
			add("本轮现场与 NVR 均无在线证据", "复核供电、地址及未参与体检的录像机")
		}
		owners := mounted[v.IP]
		if ip := ownerAddress.FindString(v.Recorder); ip != "" && len(owners) > 0 && !slices.Contains(owners, ip) {
			add("录像机归属不一致", strings.Join(owners, "、"))
		}
		actual := slices.Clone(servers[v.IP])
		for _, own := range owners {
			actual = append(actual, servers[own]...)
		}
		if ip := ownerAddress.FindString(v.Server); ip != "" && len(actual) > 0 && !slices.Contains(actual, ip) {
			add("上报平台不一致", strings.Join(actual, "、"))
		}
	}
	for _, ip := range sortedKeys(live) {
		d := live[ip]
		if !listed[ip] {
			a.Rows = append(a.Rows, Discrepancy{ip, "", d.Serial, "现场在线，平台清单缺失", d.Kind})
		}
	}
	return a
}
func sortedKeys[T any](rows map[string]T) []string {
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
