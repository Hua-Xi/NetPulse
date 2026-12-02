package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"net"
	"net/netip"
	"netpulse/internal/l2radar"
	"netpulse/internal/playbook"
	"netpulse/internal/projectio"
	"netpulse/internal/scanner"
	"netpulse/internal/sitechecks"
	"netpulse/internal/speedtest"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (a *App) BranchTrees() ([]playbook.Tree, error) { return playbook.Trees(a.ctx, a.store) }

func (a *App) ImportBranchTree() (string, error) {
	p, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "导入社区排障剧本", Filters: []runtime.FileFilter{{DisplayName: "社区剧本", Pattern: "*.netpulse-playbook.json"}}})
	if e != nil || p == "" {
		return "", e
	}
	f, e := os.Open(p)
	if e != nil {
		return "", e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, playbook.MaxTreeBytes+1))
	if e != nil {
		return "", e
	}
	t, e := playbook.SaveTree(a.ctx, a.store, b)
	return t.Name, e
}

type BranchImportReport struct {
	Names  []string `json:"names"`
	Issues []string `json:"issues"`
}

func (a *App) ImportBranchFiles() (BranchImportReport, error) {
	var report BranchImportReport
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "批量导入剧本 JSON 或 ZIP", Filters: []runtime.FileFilter{{DisplayName: "剧本 JSON 或 ZIP", Pattern: "*.json;*.zip"}}})
	if err != nil || len(paths) == 0 {
		return report, err
	}
	if len(paths) > playbook.MaxBundleFiles {
		return report, errors.New("每次最多选择 64 个文件")
	}
	remaining := playbook.MaxBundleBytes
	var files []playbook.ImportFile
	for _, path := range paths {
		f, e := os.Open(path)
		if e != nil {
			report.Issues = append(report.Issues, filepath.Base(path)+"：无法打开")
			continue
		}
		b, e := io.ReadAll(io.LimitReader(f, int64(remaining)+1))
		f.Close()
		if len(b) > remaining {
			return report, errors.New("所选文件合计超过 4 MiB")
		}
		if e != nil {
			report.Issues = append(report.Issues, filepath.Base(path)+"：读取失败")
			continue
		}
		remaining -= len(b)
		files = append(files, playbook.ImportFile{Name: filepath.Base(path), Data: b})
	}
	issues, err := playbook.VisitImport(files, func(_ string, b []byte) error {
		t, e := playbook.SaveTree(a.ctx, a.store, b)
		if e == nil {
			report.Names = append(report.Names, t.Name)
		}
		return e
	})
	report.Issues = append(report.Issues, issues...)
	return report, err
}
func (a *App) saveBranchFile(name, pattern string, raw []byte) error {
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存到本机", DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: "JSON", Pattern: pattern}}})
	if path == "" || e != nil {
		return e
	}
	return projectio.Write(path, raw)
}
func (a *App) branchTree(name string) (playbook.Tree, error) {
	all, e := a.BranchTrees()
	if e != nil {
		return playbook.Tree{}, e
	}
	for _, t := range all {
		if t.Name == name {
			return t, nil
		}
	}
	return playbook.Tree{}, errors.New("在当前现场找不到这份剧本")
}
func (a *App) ExportBranchTree(name string) error {
	t, e := a.branchTree(name)
	if e != nil {
		return e
	}
	raw, e := json.MarshalIndent(t, "", "  ")
	if e != nil {
		return e
	}
	return a.saveBranchFile("community.netpulse-playbook.json", "*.netpulse-playbook.json", raw)
}
func (a *App) ExportBranchEvidence(report string) error {
	if len(report) > 1<<20 || !json.Valid([]byte(report)) {
		return errors.New("记录太大或格式有误")
	}
	return a.saveBranchFile("NetPulse-排查记录.json", "*.json", []byte(report))
}
func (a *App) RunBranchProbe(name, id, target string, index int) (playbook.Observation, error) {
	t, e := a.branchTree(name)
	if e != nil {
		return playbook.Observation{}, e
	}
	for _, n := range t.Nodes {
		if n.ID != id || n.Type != "probe" {
			continue
		}
		return a.executeCard(n, target, index, false)
	}
	return playbook.Observation{}, errors.New("这不是可自动执行的检查节点")
}
func (a *App) branchMeasure(ctx context.Context, action, target string, index int) (string, string) {
	switch action {
	case "health", "discover", "radar", "snmp":
		r, e := sitechecks.Execute(ctx, a.store, playbook.Book{Name: "现场检查", Steps: []string{action}}, target, index, nil)
		if e != nil {
			return "yellow", e.Error()
		}
		if len(r.Rows) > 0 {
			return r.Rows[0].Status, r.Rows[0].Detail
		}
	case "dhcp_rogue":
		r, e := l2radar.ProbeUDP(ctx, index, 4)
		if e != nil {
			return "yellow", "DHCP Offer 未测或探针未完成：" + e.Error()
		}
		if r.State != "complete" {
			return "yellow", "DHCP Offer 未测或探针未完成：" + r.Detail
		}
		var sources []string
		for _, v := range r.Offers {
			sources = append(sources, fmt.Sprintf("%s（网关 %s）", v.Server, v.Gateway))
		}
		if len(sources) > 1 {
			return "red", "多 DHCP 响应，可能也有合法双机：" + strings.Join(sources, "、")
		}
		if len(sources) == 1 {
			return "green", "收到一台 DHCP 回包：" + sources[0]
		}
		return "yellow", r.Detail
	case "cloud_check":
		var details []string
		ok := 0
		for _, host := range []string{"open.ys7.com", "open.imou.com", "global.ezcloud.uniview.com"} {
			sub, cancel := context.WithTimeout(ctx, 3*time.Second)
			r, e := speedtest.SSL(sub, host)
			cancel()
			if e == nil && r.Trusted && r.Matched {
				ok++
				details = append(details, host+" 握手成功")
			} else {
				details = append(details, host+" 未通过连接或证书检查")
			}
		}
		level := "yellow"
		if ok == 3 {
			level = "green"
		} else if ok == 0 {
			level = "red"
		}
		return level, strings.Join(details, "；")
	case "dns_race":
		rows, e := speedtest.DNS(ctx, "www.baidu.com")
		if e != nil {
			return "yellow", e.Error()
		}
		var details []string
		ok := 0
		for _, row := range rows {
			if len(row.IPs) > 0 {
				ok++
				details = append(details, fmt.Sprintf("%s %.2fms", row.Source, row.Ms))
			} else {
				details = append(details, row.Source+" 未返回地址")
			}
		}
		if ok == 0 {
			return "red", strings.Join(details, "；")
		}
		if ok < len(rows) {
			return "yellow", strings.Join(details, "；")
		}
		return "green", strings.Join(details, "；")
	case "scan", "port_check", "ssl_check":
		addr, e := netip.ParseAddr(strings.TrimSpace(target))
		if e != nil || !addr.IsValid() || addr.IsUnspecified() || addr.IsMulticast() {
			return "yellow", "请填写要查的单个设备 IP，再点此步复测"
		}
		if action == "ssl_check" {
			v, e := speedtest.SSL(ctx, "https://"+net.JoinHostPort(addr.String(), "443"))
			if e != nil {
				return "red", e.Error()
			}
			return map[string]string{"ok": "green", "warning": "yellow", "danger": "red"}[v.Level], fmt.Sprintf("%s，剩余 %d 天", v.Note, v.Days)
		}
		if action == "port_check" {
			d := net.Dialer{Timeout: 2 * time.Second}
			conn, e := d.DialContext(ctx, "tcp", net.JoinHostPort(addr.String(), "443"))
			if e != nil {
				return "red", "TCP 443 连接失败：" + e.Error()
			}
			conn.Close()
			return "green", "TCP 443 连接成功"
		}
		r, e := scanner.RunBatch(ctx, scanner.BatchConfig{Targets: addr.String(), Preset: "no_ping", Ports: "80,443,554", Concurrency: 3, TimeoutMS: 650}, nil)
		if e != nil {
			return "yellow", e.Error()
		}
		var open []string
		for _, h := range r.Hosts {
			for _, s := range h.Services {
				if s.State == "open" {
					open = append(open, fmt.Sprint(s.Port))
				}
			}
		}
		if len(open) == 0 {
			return "yellow", "所测 80、443、554 端口均未确认开放"
		}
		return "green", "开放端口 " + strings.Join(open, "、")
	}
	return "yellow", "没有拿到检查结果"
}
