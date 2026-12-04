// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"time"

	"netpulse.mobile/internal/lanbench"
)

type reportRun struct {
	site, source, scope string
	at                  int64
	r                   *Result
}
type FieldRequest struct {
	Source   string         `json:"source"`
	Adapter  int            `json:"adapter"`
	Sentinel SentinelConfig `json:"sentinel"`
	File     []byte         `json:"file,omitempty"`
	Masked   bool           `json:"masked"`
}

func (m *Manager) Platform(site, source string, data []byte) (PlatformAudit, error) {
	rows, e := ImportPlatform(data)
	if e != nil {
		return PlatformAudit{}, e
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.network.r == nil || m.network.site != site || m.network.source != source || m.state.Running {
		return PlatformAudit{}, errors.New("请先完成所选网卡的整网诊断，再导入平台表")
	}
	m.audit = comparePlatform(rows, m.network.r)
	return m.audit, nil
}

type table struct {
	Title string
	Heads []string
	Rows  [][]string
}

func (t *table) row(v ...any) {
	line := []string{}
	for _, x := range v {
		line = append(line, fmt.Sprint(x))
	}
	t.Rows = append(t.Rows, line)
}
func section(title string, heads ...string) table { return table{Title: title, Heads: heads} }
func date(ms int64) string {
	if ms == 0 {
		return "未记录"
	}
	return time.UnixMilli(ms).Local().Format("2006-01-02 15:04:05")
}
func maskSerial(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	return string(r[:max(0, len(r)-6)]) + "******"
}
func (m *Manager) HTML(site, source string, masked bool, s SentinelView, bench lanbench.ClientStatus) (string, error) {
	m.mu.Lock()
	network, segment, audit := m.network, m.segment, m.audit
	m.mu.Unlock()
	if network.site != site || network.source != source {
		network = reportRun{}
		audit = PlatformAudit{}
	}
	if segment.site != site || segment.source != source {
		segment = reportRun{}
	}
	if network.r == nil && segment.r == nil && s.Started == 0 {
		return "", errors.New("请先在当前网卡完成诊断或启动哨兵")
	}
	tables := []table{}
	verdict, tone := "仅有路径样本，设备状态待核对", "warn"
	overview := section("核心指标", "检测时间", "NVR 已查/总数", "在线/离线通道", "异常硬盘", "设备实报 / 配置上限 Mbps", "时钟异常", "重复 / 疑似漏录 / 历史失联")
	devices := section("NVR 体检", "IP · 品牌型号", "在线 / 离线", "异常盘", "实报 / 配置 Mbps", "平台与云端", "本地录像计划", "时钟与校时")
	streams := section("高码流与 H.264 复核清单", "NVR / 通道", "编码", "配置 kbps", "设备实报 kbps", "RTSP 短时实测 kbps")
	auditTable := section("设备台账与三表对账", "类别", "IP", "点位 / 序列号", "核对依据")
	fixes := section("整改建议（按优先级）", "优先级", "依据", "建议")
	if r := network.r; r != nil {
		verdict, tone = r.Verdict, r.Tone
		models := map[string]string{}
		for _, v := range r.Observations {
			models[v.IP] = v.Model
		}
		clockCount := 0
		for _, n := range r.Recorders {
			var platforms []string
			record, clock := "未上报", "未上报"
			if d := n.Streams.Depth; d != nil {
				record = d.Recording
				clock = strings.Join([]string{d.Clock, d.Mode, d.NTP}, " ")
				if d.ClockTone == "warn" || d.ClockTone == "bad" {
					clockCount++
					fixes.row(map[bool]string{true: "高", false: "中"}[d.ClockTone == "bad"], n.IP+" "+d.Clock, "核对校时，偏差会影响回放取证与国标注册")
				}
				for _, p := range d.Platforms {
					platforms = append(platforms, strings.TrimSpace(strings.Join([]string{p.Protocol, p.State, p.Host, p.Port, p.ID, p.Registration}, " ")))
				}
				for _, id := range d.Disabled {
					for _, ch := range n.OnlineChannels {
						if id == ch {
							fixes.row("中", n.IP+" 在线通道 "+id+" 未启用本地录像", "如使用 CVR，以平台存储计划为准")
						}
					}
				}
			}
			if n.Error != "" {
				devices.row(n.IP+" "+n.Vendor, "未完成", "—", "—", "—", "—", "—")
				continue
			}
			devices.row(n.IP+" "+n.Vendor+" "+models[n.IP], fmt.Sprintf("%d / %d", n.Online, n.Offline), n.DisksBad, fmt.Sprintf("%.2f / %.2f", n.Streams.LiveMbps, n.Streams.ConfigMbps), strings.Join(platforms, " · "), record, clock)
			if n.DisksBad+n.Offline > 0 {
				fixes.row("高", n.IP+" 设备上报通道离线或硬盘异常", "现场核对电源、硬盘与录像可回放性")
			}
			for _, v := range n.Streams.High {
				measured := "未取样"
				for _, s := range n.Streams.Streams {
					if s.ID == v.ID && s.SampleKbps > 0 {
						measured = fmt.Sprintf("%.1f", s.SampleKbps)
						break
					}
				}
				streams.row(n.IP+" / "+v.ID, v.Codec, v.ConfigKbps, v.LiveKbps, measured)
			}
		}
		if len(r.Findings) > 0 {
			fixes.row("高", "本轮被动诊断记录了二层异常线索", "核对 ARP 身份、DHCP 服务来源与交换机端口数据")
		}
		if len(streams.Rows) > 0 {
			fixes.row("低", "通道使用 H.264 或配置高码流", "依画质及留存要求复核编码和带宽")
		}
		if len(audit.Rows) > 0 {
			fixes.row("中", "导入平台清单与现场证据存在差异", "按三表对账逐项核对点位与录像机归属")
		}
		counts := "未核对"
		if a := r.Reconciliation; a != nil {
			counts = fmt.Sprintf("%d / %d / %d", len(a.Repeated), len(a.Unlisted), len(a.Missing))
			for _, v := range a.Repeated {
				links := []string{}
				for _, mount := range v.Mounts {
					links = append(links, mount.NVR+" 通道 "+mount.Channel)
				}
				auditTable.row("重复挂载", v.IP, "", strings.Join(links, "、"))
			}
			for _, v := range a.Unlisted {
				auditTable.row("现场在线未收录", v.IP, "", "仅核对本次体检的 NVR")
			}
			for _, v := range a.Missing {
				auditTable.row("历史未复见", v.Device.IP, "", v.At)
			}
		}
		overview.row(date(network.at), fmt.Sprintf("%d / %d", r.Checked, len(r.Recorders)), fmt.Sprintf("%d / %d", r.Online, r.Offline), r.DisksBad, fmt.Sprintf("%.2f / %.2f", r.LiveMbps, r.ConfigMbps), clockCount, counts)
		for _, v := range audit.Rows {
			name, serial := v.Name, v.Serial
			if masked {
				name = "已打码"
				serial = maskSerial(serial)
			}
			auditTable.row(v.Issue, v.IP, name+" "+serial, v.Actual)
		}
		if audit.Count > 0 {
			auditTable.Title += fmt.Sprintf("（平台清单 %d 行）", audit.Count)
		}
		if segment.r == nil || network.at > segment.at {
			segment = network
		}
	}
	paths := section("分段丢包对照", "位置", "有效探测", "回包", "丢包率", "P95 ms")
	if segment.r != nil {
		seg := segment.r.Segment
		for _, g := range seg.Groups {
			paths.row(g.Name, g.Attempts, g.Replies, fmt.Sprintf("%.1f%%", g.Loss), fmt.Sprintf("%.1f", g.P95))
		}
		if seg.Bad {
			fixes.row("中", "端到端路径异常", "待交换机端口数据核实。"+seg.Verdict)
		}
	}
	speed := section("最近一次内网对打测速", "时间", "目标", "上传 / 下载 Mbps", "空载 / 满载平均 Ping 与 P95", "业务熔断")
	if b := bench.Result; b != nil && bench.Source == source {
		lat := "未采样"
		if b.Timing != nil {
			lat = fmt.Sprintf("平均 %.1f / %.1f ms · P95 %.1f / %.1f ms", b.Timing.Idle.Average, b.Timing.Load.Average, b.Timing.Idle.P95, b.Timing.Load.P95)
		}
		up, down := "未采样", "未采样"
		if b.Upload != nil {
			up = fmt.Sprintf("%.2f", b.Upload.Average)
		}
		if b.Download != nil {
			down = fmt.Sprintf("%.2f", b.Download.Average)
		}
		speed.row(date(bench.StartedAt), bench.Target, up+" / "+down, lat, map[bool]string{true: "已触发", false: "未触发"}[b.Protection != ""])
	}
	timeline := section("过夜哨兵异常时间轴", "开始", "最近异常 / 恢复", "受影响设备", "受影响组 / 同轮同步组", "峰值延迟", "峰值轮丢包率")
	if s.Started != 0 {
		timeline.Title += fmt.Sprintf(" · %s 起，%d 轮，共 %d 例，保留最近 %d 例", date(s.Started), s.Rounds, s.Total, len(s.Events))
		if s.Note != "" {
			timeline.Title += " · " + s.Note
		}
		for _, e := range s.Events {
			end := "尚未观察到恢复"
			if e.Recovered != 0 {
				end = date(e.Recovered)
			}
			syncTimes := []string{}
			for _, o := range e.Overlaps {
				syncTimes = append(syncTimes, fmt.Sprintf("%s：首次 %s，最近 %s，共 %d 轮", o.Groups, date(o.First), date(o.Last), o.Rounds))
			}
			timeline.row(date(e.Start), date(e.Last)+" / "+end, strings.Join(e.Devices, "、"), strings.Join(e.Groups, "、")+" / "+strings.Join(syncTimes, "；"), fmt.Sprintf("%.1f ms", e.Peak), fmt.Sprintf("%.1f%%", e.PeakLoss))
		}
	}
	// Stable priority order across recorders.
	ordered := [][]string{}
	for _, p := range []string{"高", "中", "低"} {
		for _, r := range fixes.Rows {
			if r[0] == p {
				ordered = append(ordered, r)
			}
		}
	}
	fixes.Rows = ordered
	tables = append(tables, devices, streams, auditTable, paths, speed, timeline, fixes)
	scope := network.scope
	if scope == "" {
		scope = segment.scope
	}
	var buf bytes.Buffer
	e := offline.Execute(&buf, struct {
		Verdict, Tone, Source, Scope, Time string
		Overview                           table
		Tables                             []table
	}{verdict, tone, source, scope, date(time.Now().UnixMilli()), overview, tables})
	return buf.String(), e
}

var offline = template.Must(template.New("field").Parse(`<!doctype html><html lang="zh-CN"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>现场网络与监控体检报告</title><style>
*{box-sizing:border-box}body{font:15px/1.55 sans-serif;color:#182a36;margin:2em auto;padding:0 1em;max-width:1160px}header{border-bottom:3px solid #175d69}.good{color:#146b40}.warn{color:#865100}.bad{color:#962e25}.metrics{display:flex;flex-wrap:wrap}.metric{border-left:3px solid #216675;background:#f0f6f6;padding:.55em .85em;margin:0 .65em .65em 0;min-width:9em}.metric strong{display:block;font-size:1.15em}h2{font-size:1.18em;margin-top:1.8em}table{border-collapse:collapse;width:100%}td,th{padding:.5em;border:1px solid #c4cfd3;text-align:left;overflow-wrap:anywhere}th{background:#eaf1f3}@page{size:A4 landscape;margin:12mm}@media print{body{font-size:10pt;padding:0;margin:0}thead{display:table-header-group}tr,h2{break-inside:avoid}h2{break-after:avoid}}
</style><header><h1>现场网络与监控体检报告</h1><h2 class="{{.Tone}}">{{.Verdict}}</h2><p>导出于 {{.Time}} · 现场网口 {{.Source}} · {{.Scope}}</p></header>{{with .Overview.Rows}}<h2>核心指标</h2><div class="metrics">{{range $i,$v:=index . 0}}<div class="metric">{{index $.Overview.Heads $i}}<strong>{{$v}}</strong></div>{{end}}</div>{{end}}{{range .Tables}}<section><h2>{{.Title}}</h2>{{if .Rows}}<table><thead><tr>{{range .Heads}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Rows}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table>{{else}}<p>本轮无可列出的记录。</p>{{end}}</section>{{end}}</html>`))
