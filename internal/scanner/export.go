package scanner

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"html/template"
	"strconv"
	"strings"
)

var htmlReport = template.Must(template.New("report").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><title>NetPulse 资产报告</title><style>body{font:15px system-ui;margin:3em;color:#20343a}table{border-collapse:collapse;width:100%}th,td{text-align:left;border-bottom:1px solid #ccd8dc;padding:.6em}small{color:#47656f}</style><h1>资产与服务报告</h1><p>{{.Time}} · {{.Source}} · {{len .Hosts}} 台主机</p>{{range .Hosts}}<h2>{{.Address}} {{.Name}}</h2><small>{{.State}} · {{.Vendor}} {{.MAC}} · {{.Kind}} {{.OS}}</small>{{range .Evidence}}<p>{{.ID}} · {{.Output}}</p>{{end}}{{range .Route}}<p>{{.TTL}} · {{.IP}} · {{.RTT}} ms</p>{{end}}<table><tr><th>端口</th><th>状态</th><th>服务与证据</th><th>运维说明</th></tr>{{range .Services}}<tr><td>{{.Port}}/{{.Protocol}}</td><td>{{.State}}<br>{{.Reason}}</td><td>{{.Name}} {{.Product}} {{.Version}} {{.Title}} {{range .Evidence}}{{.ID}} {{.Output}} {{end}} {{.Issuer}} {{with .CertDays}}证书剩余 {{.}} 天{{end}}</td><td>{{.Note}} {{.Risk}}</td></tr>{{end}}{{range .Groups}}<tr><td>{{.Ports}}/{{.Protocol}}</td><td>{{.State}}</td><td>{{.Reason}}</td><td>{{.Count}} 个端口</td></tr>{{end}}</table>{{end}}</html>`))

func Export(r Report, format string) ([]byte, error) {
	var buf bytes.Buffer
	switch format {
	case "json":
		return json.MarshalIndent(r, "", "  ")
	case "xml":
		return exportXML(r)
	case "html":
		err := htmlReport.Execute(&buf, r)
		return buf.Bytes(), err
	case "csv":
		buf.WriteString("\ufeff")
		w := csv.NewWriter(&buf)
		w.UseCRLF = true
		_ = w.Write([]string{"地址", "主机名", "MAC", "厂商", "类型线索", "主机状态", "协议", "端口", "状态", "原因", "服务", "产品", "标题", "证书颁发者", "剩余天数", "用途", "风险", "版本", "系统 / 脚本 / 路由证据"})
		for _, h := range r.Hosts {
			for _, g := range h.Groups {
				cells := []string{h.Address, h.Name, h.MAC, h.Vendor, h.Kind, h.State, g.Protocol, g.Ports, g.State, g.Reason, "", "", "", "", "", "", ""}
				cells = append(cells, "", hostEvidence(h))
				if err := writeCells(w, cells); err != nil {
					return nil, err
				}
			}
			ss := h.Services
			if len(ss) == 0 && len(h.Groups) == 0 {
				ss = []Service{{}}
			}
			for _, s := range ss {
				port, days := "", ""
				if s.Port != 0 {
					port = strconv.Itoa(s.Port)
				}
				if s.CertDays != nil {
					days = strconv.Itoa(*s.CertDays)
				}
				cells := []string{h.Address, h.Name, h.MAC, h.Vendor, h.Kind, h.State, s.Protocol, port, s.State, s.Reason, s.Name, s.Product, s.Title, s.Issuer, days, s.Note, s.Risk}
				cells = append(cells, s.Version, hostEvidence(h)+" "+evidenceText(s.Evidence))
				if e := writeCells(w, cells); e != nil {
					return nil, e
				}
			}
		}
		w.Flush()
		return buf.Bytes(), w.Error()
	default:
		return nil, errors.New("请选择 XML、JSON、CSV 或 HTML")
	}
}

func writeCells(w *csv.Writer, cells []string) error {
	for i, v := range cells {
		t := strings.TrimSpace(v)
		if t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
			cells[i] = "'" + v
		}
	}
	return w.Write(cells)
}

func evidenceText(in []Evidence) string {
	var a []string
	for _, e := range in {
		a = append(a, e.ID+" "+e.Output)
	}
	return strings.Join(a, " / ")
}
func hostEvidence(h Host) string {
	var a []string
	for _, v := range h.Route {
		a = append(a, strconv.Itoa(v.TTL)+" "+v.IP+" "+v.RTT)
	}
	return strings.TrimSpace(h.OS + " " + evidenceText(h.Evidence) + " " + strings.Join(a, ", "))
}
