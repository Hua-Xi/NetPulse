package diag

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"math"
	"strconv"
	"strings"
)

const maxReportBytes = 32 * 1024 * 1024

func ExportJSON(v any) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) > maxReportBytes {
		return nil, errors.New("报告超过 32 MiB 上限")
	}
	return append(data, '\n'), nil
}

func reportObject(v any) (map[string]any, []byte, error) {
	data, err := ExportJSON(v)
	if err != nil {
		return nil, nil, err
	}
	var object map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err = decoder.Decode(&object); err != nil || object == nil {
		return nil, nil, errors.New("报告必须是会话对象")
	}
	return object, data, nil
}

// ExportCSV includes samples or per-hop statistics. All untrusted strings that
// a spreadsheet could interpret as formulas are prefixed with an apostrophe.
func ExportCSV(v any) ([]byte, error) {
	object, _, err := reportObject(v)
	if err != nil {
		return nil, err
	}
	var buffer bytes.Buffer
	buffer.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM for Windows Excel.
	w := csv.NewWriter(&buffer)
	header := []string{"会话ID", "类型", "目标", "开始时间", "状态", "记录类型", "序号", "时间", "地址", "协议", "结果", "延迟ms", "TTL", "发送数", "收到数", "丢包百分比", "最后ms", "平均ms", "最小ms", "最大ms", "错误", "白话原因", "排查建议", "载荷字节", "MTU", "MAC", "厂商", "是否回应", "抖动ms", "P95ms", "HTTP状态码", "DNSms", "TCPms", "TLSms", "TTFBms", "总耗时ms", "证书签发者", "证书剩余天数", "关键字匹配", "正文已截断", "反向域名", "DNS回答", "TCP补充探测", "TCP补充端口", "TCP补充状态", "TCP补充RTTms", "MTR轮次", "疑似环路", "原路由地址", "新路由地址"}
	if err = w.Write(header); err != nil {
		return nil, err
	}
	write := func(kind string, row map[string]any) error {
		e := sampleExplanation(row)
		if kind == "routeChanges" {
			e = Explanation{"路由地址变化", "同一 TTL 的回应地址与先前轮次不同。", "可能是路由切换或负载均衡；结合终点丢包、延迟和业务现象判断。"}
		}
		if kind == "stats" || kind == "sizeResults" {
			e = Explanation{"测量汇总", "此行是成功回应与未成功回应的统计。", "ICMP 未回应可能由过滤或限速导致，UDP 静默也不表示端口关闭。"}
		}
		round := str(row["round"])
		if round == "" {
			round = str(object["round"])
		}
		cells := []string{str(object["id"]), str(object["kind"]), str(object["target"]), str(object["startedAt"]), str(object["state"]), kind,
			str(row["seq"]), str(row["time"]), str(row["address"]), str(row["protocol"]), str(row["status"]), str(row["rttMs"]), str(row["ttl"]),
			str(row["sent"]), str(row["received"]), str(row["lossPercent"]), str(row["lastMs"]), str(row["avgMs"]), first(row, "minMs", "bestMs"), first(row, "maxMs", "worstMs"), str(row["error"]), e.Cause, e.Advice, str(row["size"]), str(row["mtu"]), str(row["mac"]), str(row["vendor"]), str(row["online"]), str(row["jitterMs"]), str(row["p95Ms"]), str(row["httpStatus"]), str(row["dnsMs"]), str(row["tcpMs"]), str(row["tlsMs"]), str(row["ttfbMs"]), str(row["totalMs"]), str(row["certIssuer"]), str(row["certDays"]), str(row["keywordMatched"]), str(row["bodyTruncated"]), str(row["hostname"]), str(row["answers"]), str(row["fallback"]), str(row["fallbackPort"]), str(row["fallbackStatus"]), str(row["fallbackRttMs"]), round, str(object["loopDetected"]), str(row["from"]), str(row["to"])}
		for i := range cells {
			cells[i] = safeCell(cells[i])
		}
		return w.Write(cells)
	}
	for _, name := range []string{"samples", "hops", "sizeResults", "sweepResults", "routeChanges"} {
		if rows, ok := object[name].([]any); ok {
			for _, raw := range rows {
				if row, ok := raw.(map[string]any); ok {
					row = flattenStats(row)
					if err = write(name, row); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if mtu, ok := object["mtuResult"].(map[string]any); ok {
		if rows, ok := mtu["trials"].([]any); ok {
			for _, raw := range rows {
				if row, ok := raw.(map[string]any); ok {
					if err = write("mtuTrial", row); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if stats, ok := object["stats"].(map[string]any); ok {
		if err = write("stats", stats); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return buffer.Bytes(), w.Error()
}

func sampleExplanation(row map[string]any) Explanation {
	if row["fallback"] == true {
		return Explanation{"ICMP 未响应，TCP 补充探测可达", "原始 ICMP 请求没有成功回应，但目标的某个 TCP 端口可以连接；这提示 ICMP 可能被过滤或限速。", "protocol、status 与丢包统计保留原始 ICMP 结果；fallback / fallbackPort 只提供额外连通性线索。"}
	}
	if str(row["protocol"]) == "udp" && str(row["status"]) == "timeout" {
		return ExplanationFor("udp_no_reply", 0)
	}
	return ExplanationForResult(str(row["status"]), uint32(number(row["code"])), int(number(row["httpStatus"])))
}

func flattenStats(row map[string]any) map[string]any {
	if stats, ok := row["stats"].(map[string]any); ok {
		copy := map[string]any{}
		for k, v := range row {
			copy[k] = v
		}
		for k, v := range stats {
			copy[k] = v
		}
		return copy
	}
	return row
}

func safeCell(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") {
		return "'" + value
	}
	return value
}

func first(row map[string]any, names ...string) string {
	for _, name := range names {
		if value, ok := row[name]; ok {
			return str(value)
		}
	}
	return ""
}
func str(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}
func number(v any) float64 {
	n, _ := strconv.ParseFloat(str(v), 64)
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return n
}

type reportRow struct {
	Seq, Time, Address, Protocol, Status, RTT, TTL, Sent, Received, Loss, Avg, Min, Max, Error, Size, MTU, MAC, Vendor, Online string
	Explanation                                                                                                                Explanation
}
type htmlReport struct {
	ID, Kind, Target, State, StartedAt, JSON string
	Samples, Hops, Other                     []reportRow
	HasChart                                 bool
	Points                                   string
	ChartMax                                 string
	ChartPoints                              []chartPoint
	Summary                                  []summaryItem
	MTUReason                                string
	MTUTrials                                []reportRow
	RouteChanges                             []htmlRouteChange
	LoopDetected                             bool
}

type chartPoint struct{ X, Y string }
type summaryItem struct{ Label, Value string }
type htmlRouteChange struct{ Round, TTL, Time, From, To string }

func ExportHTML(v any) ([]byte, error) {
	object, data, err := reportObject(v)
	if err != nil {
		return nil, err
	}
	r := htmlReport{ID: str(object["id"]), Kind: str(object["kind"]), Target: str(object["target"]), State: str(object["state"]), StartedAt: str(object["startedAt"]), JSON: string(data)}
	r.LoopDetected = object["loopDetected"] == true
	if changes, ok := object["routeChanges"].([]any); ok {
		for _, raw := range changes {
			if row, ok := raw.(map[string]any); ok {
				r.RouteChanges = append(r.RouteChanges, htmlRouteChange{str(row["round"]), str(row["ttl"]), str(row["time"]), str(row["from"]), str(row["to"])})
			}
		}
	}
	if stats, ok := object["stats"].(map[string]any); ok {
		for _, field := range []struct{ key, label string }{{"sent", "已发送"}, {"received", "成功回应"}, {"lossPercent", "未成功回应 %"}, {"minMs", "最小 ms"}, {"avgMs", "平均 ms"}, {"maxMs", "最大 ms"}, {"jitterMs", "抖动 ms"}, {"p95Ms", "P95 ms"}} {
			if value, ok := stats[field.key]; ok {
				r.Summary = append(r.Summary, summaryItem{field.label, str(value)})
			}
		}
	}
	if mtu, ok := object["mtuResult"].(map[string]any); ok {
		r.MTUReason = fmt.Sprintf("MTU %s / 载荷 %s 字节 · 已验证 %s · %s", str(mtu["mtu"]), str(mtu["payloadSize"]), str(mtu["verified"]), str(mtu["reason"]))
		if trials, ok := mtu["trials"].([]any); ok {
			for _, raw := range trials {
				if row, ok := raw.(map[string]any); ok {
					r.MTUTrials = append(r.MTUTrials, reportRow{MTU: str(row["mtu"]), Status: str(row["status"]), RTT: str(row["rttMs"]), Explanation: sampleExplanation(row)})
				}
			}
		}
	}
	for _, kind := range []string{"samples", "hops", "sizeResults", "sweepResults"} {
		if rows, ok := object[kind].([]any); ok {
			for _, raw := range rows {
				if row, ok := raw.(map[string]any); ok {
					row = flattenStats(row)
					item := reportRow{Seq: str(row["seq"]), Time: str(row["time"]), Address: str(row["address"]), Protocol: str(row["protocol"]), Status: str(row["status"]), RTT: str(row["rttMs"]), TTL: str(row["ttl"]), Sent: str(row["sent"]), Received: str(row["received"]), Loss: str(row["lossPercent"]), Avg: str(row["avgMs"]), Min: first(row, "minMs", "bestMs"), Max: first(row, "maxMs", "worstMs"), Error: str(row["error"]), Size: str(row["size"]), MTU: str(row["mtu"]), MAC: str(row["mac"]), Vendor: str(row["vendor"]), Online: str(row["online"]), Explanation: sampleExplanation(row)}
					if kind == "samples" {
						r.Samples = append(r.Samples, item)
					} else if kind == "hops" {
						r.Hops = append(r.Hops, item)
					} else {
						r.Other = append(r.Other, item)
					}
				}
			}
		}
	}
	if rows, ok := object["samples"].([]any); ok {
		maximum := 1.0
		for _, raw := range rows {
			if row, ok := raw.(map[string]any); ok && str(row["status"]) == "success" {
				maximum = math.Max(maximum, number(row["rttMs"]))
			}
		}
		var points []string
		connected := false
		for i, raw := range rows {
			if row, ok := raw.(map[string]any); ok && str(row["status"]) == "success" {
				x := 35.0 + float64(i)*920/math.Max(1, float64(len(rows)-1))
				y := 185 - number(row["rttMs"])*160/maximum
				command := "M"
				if connected {
					command = "L"
				}
				connected = true
				points = append(points, fmt.Sprintf("%s%.2f %.2f", command, x, y))
				r.ChartPoints = append(r.ChartPoints, chartPoint{fmt.Sprintf("%.2f", x), fmt.Sprintf("%.2f", y)})
			} else {
				connected = false
			}
		}
		r.HasChart = len(points) > 0
		r.Points = strings.Join(points, " ")
		r.ChartMax = fmt.Sprintf("%.2f ms", maximum)
	}
	var output bytes.Buffer
	if err = reportTemplate.Execute(&output, r); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

var reportTemplate = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:"><title>NetPulse 诊断报告</title>
<style>body{background:#0d131c;color:#dae3f0;font:14px 'Segoe UI','Microsoft YaHei',sans-serif;max-width:1280px;margin:auto;padding:32px}h1{color:#6de5b1;margin-bottom:8px}h2{font-size:18px;margin-top:30px}small,.muted{color:#94a2b6}dl{display:grid;grid-template-columns:110px 1fr;gap:10px;background:#151e2b;padding:20px;border-radius:10px}dt{color:#94a2b6}dd{margin:0;overflow-wrap:anywhere}table{border-collapse:collapse;width:100%;background:#111a26}th,td{padding:10px;border-bottom:1px solid #283345;text-align:left;vertical-align:top;overflow-wrap:anywhere}th{color:#a7b8d2}pre{background:#111a26;padding:20px;white-space:pre-wrap;overflow-wrap:anywhere}.scroll{overflow:auto}svg{width:100%;background:#111a26;border-radius:8px}.note{border-left:3px solid #e5b85b;padding:12px 18px;background:#1c2029}.error{color:#f2afad}@media print{body{background:white;color:#111}table,dl,pre,svg{background:#f6f6f6}th,dt,.muted,small{color:#444}}</style></head><body>
<h1>NetPulse · 网络诊断报告</h1><small>离线报告 · 0.1.0-alpha.2 · 无外部资源、无上传</small>
<dl><dt>目标</dt><dd>{{.Target}}</dd><dt>类型 / 状态</dt><dd>{{.Kind}} / {{.State}}</dd><dt>开始时间</dt><dd>{{.StartedAt}}</dd><dt>会话 ID</dt><dd>{{.ID}}</dd></dl>
<p class="note">ICMP 未响应可能由过滤或限速造成。中间跳丢包而终点正常，不能单独证明转发丢包。UDP 不响应也不能直接判定端口关闭。报告保留原始目标与本地地址，分享前请确认内容。</p>
{{if .Summary}}<h2>测量汇总</h2><dl>{{range .Summary}}<dt>{{.Label}}</dt><dd>{{.Value}}</dd>{{end}}</dl>{{end}}
{{if .MTUReason}}<h2>Path MTU</h2><p>{{.MTUReason}}</p><table><thead><tr><th>IP 包大小</th><th>结果</th><th>RTT ms</th><th>解释</th></tr></thead><tbody>{{range .MTUTrials}}<tr><td>{{.MTU}}</td><td>{{.Status}}</td><td>{{.RTT}}</td><td>{{.Explanation.Cause}}</td></tr>{{end}}</tbody></table>{{end}}
{{if .HasChart}}<h2>响应延迟</h2><p class="muted">成功响应按时间序列绘制；空缺对应没有成功响应的测量。纵轴最大值 {{.ChartMax}}。</p><svg viewBox="0 0 1000 210" role="img" aria-label="成功响应延迟曲线"><path d="M35 20V185H970 M35 105H970 M35 25H970" fill="none" stroke="#324159"/><path d="{{.Points}}" fill="none" stroke="#6de5b1" stroke-width="2"/>{{range .ChartPoints}}<circle cx="{{.X}}" cy="{{.Y}}" r="2" fill="#6de5b1"/>{{end}}</svg>{{end}}
{{if .Samples}}<h2>Ping 测量记录</h2><div class="scroll"><table><thead><tr><th>序号 / 时间</th><th>地址 / 协议</th><th>状态</th><th>RTT ms</th><th>白话解释与建议</th></tr></thead><tbody>{{range .Samples}}<tr><td>{{.Seq}}<br><small>{{.Time}}</small></td><td>{{.Address}}<br>{{.Protocol}}</td><td>{{.Status}}</td><td>{{.RTT}}</td><td>{{.Explanation.Cause}}<br><small>{{.Explanation.Advice}}</small>{{if .Error}}<br><span class="error">{{.Error}}</span>{{end}}</td></tr>{{end}}</tbody></table></div>{{end}}
{{if .Hops}}<h2>MTR 路由统计</h2><div class="scroll"><table><thead><tr><th>跳数</th><th>地址</th><th>发送 / 收到</th><th>丢包 %</th><th>平均 / 最小 / 最大 ms</th><th>解释</th></tr></thead><tbody>{{range .Hops}}<tr><td>{{.TTL}}</td><td>{{.Address}}</td><td>{{.Sent}} / {{.Received}}</td><td>{{.Loss}}</td><td>{{.Avg}} / {{.Min}} / {{.Max}}</td><td>{{.Explanation.Cause}}</td></tr>{{end}}</tbody></table></div>{{end}}
{{if .LoopDetected}}<p class="note">检测到重复路由地址，提示疑似环路；设备接口、ICMP 回应方式或负载均衡也可能出现类似现象，请结合终点与业务结果确认。</p>{{end}}
{{if .RouteChanges}}<h2>路由变化记录</h2><div class="scroll"><table><thead><tr><th>轮次</th><th>TTL</th><th>时间</th><th>原回应地址</th><th>新回应地址</th></tr></thead><tbody>{{range .RouteChanges}}<tr><td>{{.Round}}</td><td>{{.TTL}}</td><td>{{.Time}}</td><td>{{.From}}</td><td>{{.To}}</td></tr>{{end}}</tbody></table></div>{{end}}
{{if .Other}}<h2>大小 / 地址扫描结果</h2><div class="scroll"><table><thead><tr><th>地址 / 载荷字节</th><th>状态 / RTT ms</th><th>发送 / 回应 / 丢包 %</th><th>平均 / 最小 / 最大 ms</th><th>MAC / 厂商</th></tr></thead><tbody>{{range .Other}}<tr><td>{{.Address}}{{.Size}}</td><td>{{.Status}} {{.RTT}}</td><td>{{.Sent}} / {{.Received}} / {{.Loss}}</td><td>{{.Avg}} / {{.Min}} / {{.Max}}</td><td>{{.MAC}}<br>{{.Vendor}}{{if .Error}}<br><span class="error">{{.Error}}</span>{{end}}</td></tr>{{end}}</tbody></table></div>{{end}}
<h2>完整原始数据</h2><pre>{{.JSON}}</pre><p class="muted">NetPulse（网脉）本地生成 · 所有时间包含原始时区信息。</p></body></html>`))
