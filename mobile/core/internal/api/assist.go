package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"netpulse.mobile/internal/ai"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/handover"
	"netpulse.mobile/internal/playbook"
	"netpulse.mobile/internal/privacy"
	"netpulse.mobile/internal/topology"
	"netpulse.mobile/internal/watchdiag"
	"strings"
)

type assistPreview struct {
	Question  string                 `json:"question"`
	WatchDiag bool                   `json:"watchdiag"`
	Ghost     bool                   `json:"ghost"`
	Inventory bool                   `json:"inventory"`
	Topology  bool                   `json:"topology"`
	Reports   []handover.Observation `json:"reports"`
}

func (s *Server) handleAssist(r *http.Request, sub string) (any, error) {
	switch sub {
	case "catalog":
		return map[string]any{"presets": ai.Presets, "playbooks": playbook.Workflows, "recovery": playbook.Recovery}, nil
	case "preview":
		var v assistPreview
		if e := parse(r, &v); e != nil {
			return nil, errors.New("预览参数无效")
		}
		question := strings.TrimSpace(v.Question)
		if question == "" || len(question) > 8000 || len(v.Reports) > 12 {
			return nil, errors.New("请输入问题，最多附带 12 条记录")
		}
		lines := []string{"问题", privacy.Redact(question)}
		if v.Inventory || v.Topology {
			p, _ := s.store.Snapshot()
			if v.Inventory {
				lines = append(lines, fmt.Sprintf("资产摘要：已登记 %d 台设备，%d 次扫描，%d 项地址预留。", len(p.Assets), len(p.Scans), len(p.Reservations)))
			}
			if v.Topology {
				g := topology.Build(p, s.net.Links())
				var lldp, fdb, inferred int
				for _, node := range g.Nodes {
					switch {
					case strings.Contains(node.Evidence, "LLDP 邻居"):
						lldp++
					case strings.Contains(node.Evidence, "FDB 单一"):
						fdb++
					case strings.Contains(node.Evidence, "待核对"):
						inferred++
					}
				}
				lines = append(lines, fmt.Sprintf("拓扑摘要：%d 个节点（含端口），%d 处 LLDP 邻居记录，%d 个终端具有 MAC 表端口证据，%d 处逻辑归属待核对。", len(g.Nodes), lldp, fdb, inferred))
			}
		}
		if v.WatchDiag {
			b, err := json.Marshal(watchdiag.Evidence(s.lanBench.Activity().Client, s.watchDiag.Status()))
			if err != nil {
				return nil, err
			}
			lines = append(lines, "本机最近的带宽、分段丢包与录像机诊断实测摘要", string(b))
		}
		if v.Ghost {
			report, err := s.measure.readCurrentSite()
			if err != nil {
				lines = append(lines, "幽灵丢包：本次尚无已完成的采样。")
			} else {
				lines = append(lines, ghostSummary(report)...)
			}
		}
		for _, v := range v.Reports {
			if len(v.Title) > 128 || len(v.Summary) > 1000 {
				return nil, errors.New("单条记录过长，请减少附件")
			}
			lines = append(lines, "检查记录 · "+privacy.Redact(v.Title+" · "+v.Summary))
		}
		return map[string]string{"reviewed": strings.Join(lines, "\n")}, nil
	case "ask":
		var v ai.Ask
		if e := parse(r, &v); e != nil {
			return nil, errors.New("AI 请求格式无效")
		}
		result, e := ai.Answer(r.Context(), v, nil)
		if e != nil {
			return nil, e
		}
		return map[string]string{"answer": result}, nil
	case "xlsx":
		var v handover.Export
		if e := parse(r, &v); e != nil {
			return nil, errors.New("报表参数无效")
		}
		p, board, e := s.store.HandoverSnapshot()
		if e != nil {
			return nil, e
		}
		b, e := handover.BookWithIssues(p, v, board.Items, s.net.Links().Interfaces...)
		if e != nil {
			return nil, e
		}
		return map[string][]byte{"base64": b}, nil
	default:
		return nil, nil
	}
}

// Keep roles and timings for diagnosis without handing target addresses or route names to the provider.
func ghostSummary(report ghostloss.Report) []string {
	roles := [...]string{"本机网关", "内网汇聚", "出口路由", "公网目标"}
	lines := []string{fmt.Sprintf("最近完成的幽灵丢包：%d 轮同轴采样。", len(report.Frames))}
	for i, target := range report.Config.Targets {
		if target == "" || i >= len(roles) {
			continue
		}
		var responses, lost, unknown int
		var maxRTT float64
		for _, frame := range report.Frames {
			if i >= len(frame.Points) || frame.Points[i].Unknown {
				unknown++
				continue
			}
			p := frame.Points[i]
			if p.OK {
				responses++
				maxRTT = max(maxRTT, p.RTT)
			} else {
				lost++
			}
		}
		row := fmt.Sprintf("%s：%d 次回应，%d 次未回应，%d 次未知", roles[i], responses, lost, unknown)
		if responses > 0 {
			row += fmt.Sprintf("，最高延迟 %.1f 毫秒", maxRTT)
		}
		lines = append(lines, row+"。")
	}
	return lines
}
