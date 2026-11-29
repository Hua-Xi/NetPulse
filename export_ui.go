package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"image/png"
	"os"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) SaveInspectionPNG(encoded string) (string, error) {
	return a.savePNG(encoded, "巡检平面图", 3200, 3200)
}
func (a *App) SaveResultPNG(encoded string) (string, error) {
	return a.savePNG(encoded, "结果长图", 960, 16000)
}
func (a *App) savePNG(encoded, title string, maxWidth, maxHeight int) (string, error) {
	if len(encoded) > 48<<20 {
		return "", errors.New("导出图片过大")
	}
	b, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > maxWidth || cfg.Height > maxHeight {
		return "", errors.New("无效的 PNG 图片")
	}
	return a.saveDocument(title, "png", b)
}
func (a *App) saveDocument(title, ext string, data []byte) (string, error) {
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存" + title, DefaultFilename: "NetPulse-" + title + "." + ext, Filters: []runtime.FileFilter{{DisplayName: title, Pattern: "*." + ext}}})
	if path == "" || err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0600)
}

type Acceptance struct {
	Title      string     `json:"title"`
	At         string     `json:"at"`
	Scope      string     `json:"scope"`
	Conclusion string     `json:"conclusion"`
	Evidence   string     `json:"evidence"`
	Next       string     `json:"next"`
	Project    string     `json:"project"`
	Tester     string     `json:"tester"`
	Note       string     `json:"note"`
	Columns    []string   `json:"columns"`
	Rows       [][]string `json:"rows"`
}

var acceptanceTemplate = template.Must(template.New("acceptance").Parse(`<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"><title>NetPulse · A4 验收单</title><style>@page{size:A4;margin:15mm}*{box-sizing:border-box}body{max-width:180mm;margin:14mm auto;color:#172d34;font:14px/1.6 "Microsoft YaHei",sans-serif}h1{border-bottom:3px solid #28685a;padding-bottom:6px}h2{font-size:16px}p,td{overflow-wrap:anywhere;white-space:pre-wrap}table{border-collapse:collapse;width:100%;font-size:12px}td,th{padding:5px 7px;border:1px solid #a4afb2;text-align:left}thead{display:table-header-group}tr{break-inside:avoid}footer{margin-top:32px}@media print{body{margin:0;max-width:none}.screen{display:none}}</style></head><body><p class="screen">按 Ctrl+P 打印，或选择“另存为 PDF”。</p><h1>网络现场验收单</h1><p>{{.Title}} · {{.At}}</p><p>点位 / 项目　{{.Project}}<br>测试人　{{.Tester}}<br>测试范围　{{.Scope}}</p><h2>实测结论</h2><p>{{.Conclusion}}<br>{{.Evidence}}<br>{{.Next}}</p>{{if .Note}}<h2>结论备注</h2><p>{{.Note}}</p>{{end}}<h2>实测明细</h2><table><thead><tr>{{range .Columns}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table><footer>现场签收 ____________________　　 日期 ____________________<br>内容 SHA-256　{{.Digest}}</footer></body></html>`))

// AcceptanceFingerprint hashes the ordered report fields, including the printed notes.
func (a *App) AcceptanceFingerprint(v Acceptance) (string, error) {
	return acceptanceDigest(v)
}
func acceptanceDigest(v Acceptance) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:]), nil
}
func renderAcceptance(v Acceptance) ([]byte, error) {
	if len(v.Columns) > 12 || len(v.Rows) > 200000 {
		return nil, errors.New("验收明细过多")
	}
	var b bytes.Buffer
	h, e := acceptanceDigest(v)
	if e != nil {
		return nil, e
	}
	if e := acceptanceTemplate.Execute(&b, struct {
		Acceptance
		Digest string
	}{v, h}); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}
func (a *App) SaveAcceptanceHTML(v Acceptance) (string, error) {
	b, e := renderAcceptance(v)
	if e != nil {
		return "", e
	}
	return a.saveDocument("A4验收单", "html", b)
}
