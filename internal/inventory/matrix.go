package inventory

import (
	"encoding/csv"
	"errors"
	"fmt"
	"html"
	"netpulse/internal/scanner"
	"sort"
	"strings"
	"time"
)

type Column struct {
	ID     string `json:"id"`
	Time   string `json:"time"`
	Source string `json:"source"`
	Scope  string `json:"scope"`
}
type Cell struct {
	State  string `json:"state"`
	Detail string `json:"detail"`
}
type Row struct {
	Kind   string   `json:"kind"`
	Vendor string   `json:"vendor"`
	Serial string   `json:"serial"`
	Key    string   `json:"key"`
	IP     string   `json:"ip"`
	MAC    string   `json:"mac"`
	Model  string   `json:"model"`
	Alias  string   `json:"alias"`
	Cells  []Cell   `json:"cells"`
	Tags   []string `json:"tags"`
}
type Matrix struct {
	Columns []Column       `json:"columns"`
	Rows    []Row          `json:"rows"`
	Counts  map[string]int `json:"counts"`
}

func Attendance(reports []scanner.Report, assets []Asset) (Matrix, error) {
	m := Matrix{Counts: map[string]int{}, Rows: []Row{}}
	if len(reports) < 2 || len(reports) > 8 {
		return m, errors.New("请选择 2–8 条不同的快照")
	}
	reports = append([]scanner.Report(nil), reports...)
	sort.SliceStable(reports, func(i, j int) bool {
		a, ae := time.Parse(time.RFC3339Nano, reports[i].Time)
		b, be := time.Parse(time.RFC3339Nano, reports[j].Time)
		if ae == nil && be == nil {
			return a.Before(b)
		}
		return reports[i].Time < reports[j].Time
	})
	ids := map[string]bool{}
	alias := map[string]string{}
	candidates := map[string]string{}
	for _, a := range assets {
		alias[a.Key] = a.Name
	}
	for _, r := range reports {
		if ids[r.ID] || r.ID == "" {
			return m, errors.New("快照重复或缺少标识")
		}
		ids[r.ID] = true
		m.Columns = append(m.Columns, Column{r.ID, r.Time, r.Source, r.Scope})
		for _, h := range r.Hosts {
			if h.Address != "" && strings.HasPrefix(Key(h), "mac/") {
				k := Key(h)
				prior := candidates[h.Address]
				if prior == "" || prior == k {
					candidates[h.Address] = k
				} else {
					candidates[h.Address] = "ambiguous"
				}
			}
		}
	}
	// Keep simultaneous MACs distinct. A replacement at a shared IP is recorded on the entering row.
	rows := map[string]*Row{}
	last := map[string]scanner.Host{}
	measured := map[string]scanner.Host{}
	previousIP := map[string]string{}
	for col, r := range reports {
		currentIP := map[string]string{}
		for _, h := range r.Hosts {
			if h.State != "up" {
				continue
			}
			k := Key(h)
			if k == "" {
				continue
			}
			if strings.HasPrefix(k, "ip/") && strings.HasPrefix(candidates[h.Address], "mac/") {
				k = candidates[h.Address]
			}
			row := rows[k]
			if row == nil {
				row = &Row{Key: k, Alias: alias[k], Cells: make([]Cell, len(reports))}
				rows[k] = row
			}
			row.IP = h.Address
			if h.MAC != "" {
				row.MAC = h.MAC
			}
			if h.Model != "" {
				row.Model = h.Model
			}
			if h.Kind != "" {
				row.Kind = h.Kind
			}
			if h.Vendor != "" {
				row.Vendor = h.Vendor
			}
			if h.Serial != "" {
				row.Serial = h.Serial
			}
			if h.Camera != nil && !h.CameraConflict {
				if row.Model == "" {
					row.Model = h.Camera.Model
				}
				if row.Serial == "" {
					row.Serial = h.Camera.Serial
				}
			}
			cell := Cell{State: "在线"}
			var notes []string
			if p, ok := last[k]; ok {
				if p.Address != "" && h.Address != "" && p.Address != h.Address {
					notes = append(notes, "IP "+p.Address+" → "+h.Address)
				}
			}
			if p, ok := measured[k]; ok && (len(h.Services) > 0 || len(h.Groups) > 0) {
				for _, c := range Changes(scanner.Report{Hosts: []scanner.Host{p}}, scanner.Report{Hosts: []scanner.Host{h}}, nil).Changes {
					if strings.Contains(c.Kind, "端口") {
						notes = append(notes, c.Kind+" "+c.Detail)
					}
				}
			}
			if old := previousIP[h.Address]; old != "" && old != k && strings.HasPrefix(old, "mac/") && strings.HasPrefix(k, "mac/") {
				notes = append(notes, "MAC "+strings.TrimPrefix(old, "mac/")+" → "+h.MAC)
			}
			if len(notes) > 0 {
				cell = Cell{"变更", strings.Join(notes, "；")}
			}
			row.Cells[col] = cell
			last[k] = h
			if len(h.Services) > 0 || len(h.Groups) > 0 {
				measured[k] = h
			}
			if h.Address != "" {
				currentIP[h.Address] = k
			}
		}
		for ip, key := range currentIP {
			previousIP[ip] = key
		}
	}
	for _, row := range rows {
		count := 0
		changed := false
		for i := range row.Cells {
			if row.Cells[i].State == "" {
				row.Cells[i] = Cell{"消失", "本轮未观察到在线证据"}
			} else {
				count++
				changed = changed || row.Cells[i].State == "变更"
			}
		}
		tag := func(k string) { row.Tags = append(row.Tags, k); m.Counts[k]++ }
		if row.Cells[0].State == "消失" && row.Cells[len(row.Cells)-1].State != "消失" {
			tag("新增")
		}
		if row.Cells[0].State != "消失" && row.Cells[len(row.Cells)-1].State == "消失" {
			tag("消失")
		}
		if count > 0 && count < len(row.Cells) {
			tag("部分缺席")
		}
		if changed {
			tag("变更")
		}
		m.Rows = append(m.Rows, *row)
	}
	sort.Slice(m.Rows, func(i, j int) bool { return m.Rows[i].Key < m.Rows[j].Key })
	return m, nil
}
func ExportMatrix(m Matrix, format string) ([]byte, error) {
	var b strings.Builder
	var csvw *csv.Writer
	switch format {
	case "csv":
		b.WriteString("\ufeff")
		csvw = csv.NewWriter(&b)
	case "html":
		b.WriteString("<!doctype html><meta charset=utf-8><title>扫描出席矩阵</title><h1>扫描出席矩阵</h1><p>消失表示该次快照未观察到在线证据。不同扫描范围会影响对比。</p><table border=1>")
	default:
		return nil, errors.New("请选择 CSV 或 HTML")
	}
	write := func(vals []string) {
		if csvw != nil {
			for i, v := range vals {
				if strings.ContainsAny(first(strings.TrimLeft(v, " \u00a0")), "=+-@\t\r") {
					vals[i] = "'" + v
				}
			}
			_ = csvw.Write(vals)
		} else {
			b.WriteString("<tr>")
			for _, s := range vals {
				fmt.Fprintf(&b, "<td>%s</td>", html.EscapeString(s))
			}
			b.WriteString("</tr>")
		}
	}
	cols := []string{"IP", "MAC", "型号", "备注", "分类"}
	for _, c := range m.Columns {
		cols = append(cols, c.Time+" "+c.Source)
	}
	write(cols)
	for _, r := range m.Rows {
		v := []string{r.IP, r.MAC, r.Model, r.Alias, strings.Join(r.Tags, "、")}
		for _, c := range r.Cells {
			v = append(v, strings.TrimSpace(c.State+" "+c.Detail))
		}
		write(v)
	}
	if csvw != nil {
		csvw.Flush()
	} else {
		b.WriteString("</table>")
	}
	return []byte(b.String()), nil
}
func first(s string) string {
	if s == "" {
		return ""
	}
	return s[:1]
}
