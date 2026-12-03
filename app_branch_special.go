package main

import (
	"context"
	"fmt"
	"net"
	"strings"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctv"
	"netpulse/internal/cctvprov"
	"netpulse/internal/fieldserv"
	"netpulse/internal/mactrace"
	"netpulse/internal/mystery"
	"netpulse/internal/nvr"
	"netpulse/internal/playbook"
	"netpulse/internal/printer"
	"netpulse/internal/snmpaudit"
	"netpulse/internal/wifi"
)

func (a *App) branchSpecial(ctx context.Context, action, target string, index int, p playbook.Params) (string, string) {
	switch action {
	case "arp_guard":
		return fieldserv.CheckGatewayARP(ctx, index)
	case "wifi_check":
		current, e := wifi.Current(ctx)
		if e != nil {
			return "yellow", e.Error()
		}
		if !current.Connected {
			return "yellow", "未读到当前无线连接。" + current.Note
		}
		report, e := wifi.Scan(ctx)
		if e != nil {
			return "yellow", e.Error()
		}
		level := "green"
		if current.Quality < 50 || report.LocationDenied {
			level = "yellow"
		}
		detail := fmt.Sprintf("当前信号 %d%%", current.Quality)
		for _, ap := range report.APs {
			if strings.EqualFold(ap.BSSID, current.BSSID) {
				detail += fmt.Sprintf("，信道 %d（%s）", ap.Channel, ap.Band)
				break
			}
		}
		return level, detail + "。" + report.Note
	case "printer_check":
		q := printer.Request{Role: "host"}
		if target != "" {
			q = printer.Request{Role: "direct", Target: target}
		}
		r, e := a.printerAudit(ctx, q)
		if e != nil {
			return "yellow", e.Error()
		}
		if !strings.EqualFold(r.Spooler, "running") {
			return "yellow", "打印服务状态：" + r.Spooler
		}
		return "green", fmt.Sprintf("打印服务运行中，发现 %d 个队列。%s", len(r.Queues), strings.Join(r.Findings, "；"))
	case "office_check":
		r, e := a.officeCheck(ctx, mystery.Request{Mode: "all", Target: target})
		if e != nil {
			return "yellow", e.Error()
		}
		level := "green"
		var details []string
		for _, f := range r.Findings {
			if f.Level == "fail" {
				level = "red"
			} else if f.Level == "warn" && level != "red" {
				level = "yellow"
			}
			details = append(details, f.Title+"："+f.Detail)
		}
		if len(details) == 0 {
			return "yellow", "没有读到办公网检查结果"
		}
		return level, strings.Join(details, "；")
	case "snmp_ddm":
		r, e := snmpaudit.Run(ctx, a.store, target, "")
		if e != nil {
			return "yellow", e.Error()
		}
		if len(r.Optics) == 0 {
			return "yellow", r.DDM
		}
		level := "green"
		var details []string
		for _, v := range r.Optics {
			details = append(details, fmt.Sprintf("%s %s %.2f dBm", v.Index, v.Direction, v.DBm))
			if v.Weak {
				level = "red"
			}
		}
		return level, strings.Join(details, "；")
	case "mactrace":
		r, e := mactrace.Run(ctx, a.store, target)
		if e != nil {
			return "yellow", e.Error()
		}
		if len(r.Hops) == 0 {
			return "yellow", r.Conclusion
		}
		return "green", r.Conclusion
	case "cctv_check":
		address := p.URL
		if address == "" {
			if target == "" {
				return "yellow", "请填写摄像头的 RTSP 地址"
			}
			address = "rtsp://" + net.JoinHostPort(target, "554") + "/"
		}
		rows, e := cctv.Audit(ctx, a.store, cctv.Request{Targets: []string{address}, Seconds: 3})
		if e != nil {
			return "yellow", e.Error()
		}
		r := rows[0]
		if r.Issue != "" {
			return "yellow", r.Issue
		}
		if len(r.Tracks) == 0 || r.Metrics.Packets == 0 {
			return "yellow", "未收到可统计的视频包"
		}
		level := "green"
		if r.Metrics.Missing > 0 {
			level = "yellow"
		}
		return level, fmt.Sprintf("编码 %s，收到 %d 个包，缺 %d 个包", r.Tracks[0].Codec, r.Metrics.Packets, r.Metrics.Missing)
	case "nvr_check":
		vendor, e := cameradesk.NVRVendor(ctx, a.store, target)
		if e != nil {
			return "yellow", "请先在 NVR 体检页选择厂家并保存设备账号"
		}
		dev := cctvprov.Device{IP: target, Vendor: vendor}
		cr, e := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), cameradesk.Login{})
		if e != nil {
			return "yellow", "未取得此录像机的已保存账号"
		}
		r, e := nvr.Read(ctx, dev, cr)
		if e != nil {
			return "yellow", e.Error()
		}
		if len(r.Channels) == 0 {
			return "yellow", "设备没有返回通道列表"
		}
		level := "green"
		var rows []string
		for _, c := range r.Channels {
			if c.State == "离线" {
				level = "red"
			} else if c.State != "在线" && level == "green" {
				level = "yellow"
			}
			rows = append(rows, c.ID+" "+c.State+" "+c.Reason)
		}
		return level, strings.Join(rows, "；")
	default:
		return "yellow", "无法识别这项检查"
	}
}
