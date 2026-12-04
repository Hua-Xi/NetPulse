package api

import (
	"context"
	"netpulse.mobile/internal/networkinput"

	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvrtsp"
	"netpulse.mobile/internal/discovery"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/playbook"
	"netpulse.mobile/internal/snmpaudit"
	"netpulse.mobile/internal/speedtest"
)

func (s *Server) handleTrees(r *http.Request, path string) (any, error) {
	switch path {
	case "trees":
		return playbook.BuiltinTrees()
	case "trees/library":
		return (playbook.Library{Dir: s.store.Directory()}).List()
	case "trees/library/merge":
		var q struct {
			Trees  []json.RawMessage `json:"trees"`
			Legacy bool              `json:"legacy"`
			Base   string            `json:"base"`
		}
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if len(q.Trees) > playbook.MaxBundleFiles {
			return nil, errors.New("请分批导入剧本")
		}
		return (playbook.Library{Dir: s.store.Directory()}).Merge(q.Trees, q.Legacy, q.Base)
	case "trees/import-files":
		var files []playbook.ImportFile
		if err := parse(r, &files); err != nil {
			return nil, err
		}
		var trees []playbook.Tree
		issues, err := playbook.VisitImport(files, func(_ string, b []byte) error {
			tree, e := playbook.ParseTree(b)
			if e == nil {
				trees = append(trees, tree)
			}
			return e
		})
		return struct {
			Trees  []playbook.Tree `json:"trees"`
			Issues []string        `json:"issues"`
		}{trees, issues}, err
	case "trees/digest":
		var tree playbook.Tree
		if err := parse(r, &tree); err != nil {
			return nil, err
		}
		if err := tree.Validate(); err != nil {
			return nil, err
		}
		return playbook.Digest(tree), nil
	case "trees/validate":
		raw, err := io.ReadAll(io.LimitReader(r.Body, playbook.MaxTreeBytes+1))
		if err != nil {
			return nil, err
		}
		return playbook.ParseTree(raw)
	case "trees/follow":
		var q struct {
			Tree                   playbook.Tree
			Node, Status, Evidence string
		}
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if err := q.Tree.Validate(); err != nil {
			return nil, err
		}
		for _, n := range q.Tree.Nodes {
			if n.ID == q.Node && n.Type == "probe" {
				return n.Follow(q.Status, q.Evidence)
			}
		}
		return nil, errors.New("请选择有效的检查节点")
	case "trees/check":
		var q struct {
			Action, Target, Adapter, Source, Community, User, Password, Vendor string
			Params                                                             *playbook.Params
			Confirmed                                                          bool
			Port                                                               int
		}
		if err := parse(r, &q); err != nil {
			return nil, err
		}
		if err := (playbook.Node{Type: "probe", Action: q.Action, Params: q.Params}).ValidateCard(); err != nil {
			return nil, err
		}
		p := playbook.Params{}
		if q.Params != nil {
			p = *q.Params
		}
		if p.Target != "" {
			q.Target = p.Target
		}
		q.Target = networkinput.Normalize(q.Target)
		if p.Port != 0 {
			q.Port = p.Port
		}
		seconds := p.TimeoutSec
		if seconds == 0 {
			seconds = 25
		}
		ctx, cancel := context.WithTimeout(r.Context(), time.Duration(seconds)*time.Second)
		defer cancel()
		engine := speedtest.Engine{Resolve: s.net.Resolve}
		status, evidence := "yellow", ""
		var selected *network.Interface
		for _, link := range s.net.Links().Interfaces {
			if link.IP == q.Source && link.Name == q.Adapter {
				selected = &link
				break
			}
		}
		switch q.Action {
		case "health", "office_check":
			var result network.Diagnosis
			var err error
			if selected != nil {
				target := q.Target
				if q.Action == "office_check" && target != "" && !strings.Contains(target, "://") {
					target = "http://" + target
				}
				result, err = s.net.DiagnoseOnLink(ctx, target, selected.Gateway, "", selected.DNS)
			} else {
				result, err = s.net.Diagnose(ctx, q.Target, "", "")
			}
			if err != nil {
				return nil, err
			}
			summaries := make([]string, 0, len(result.Stages))
			status = "green"
			for _, stage := range result.Stages {
				summaries = append(summaries, stage.Name+" · "+stage.Summary)
				if stage.Status == "failed" {
					status = "red"
				} else if status != "red" && (stage.Status == "unavailable" || stage.Status == "not_run") {
					status = "yellow"
				}
			}
			evidence = strings.Join(summaries, " / ")
		case "cloud_check":
			hosts := []string{"open.ys7.com", "open.imou.com", "global.ezcloud.uniview.com"}
			var details []string
			ok := 0
			for _, host := range hosts {
				check, stop := context.WithTimeout(ctx, 3*time.Second)
				cert, err := engine.SSL(check, host)
				stop()
				if err == nil && cert.Trusted && cert.Matched {
					ok++
					details = append(details, host+" 握手成功")
				} else {
					details = append(details, host+" 未通过连接或证书检查")
				}
			}
			if ok == len(hosts) {
				status = "green"
			} else if ok == 0 {
				status = "red"
			}
			evidence = strings.Join(details, "；")
		case "ssl_check":
			cert, err := engine.SSL(ctx, q.Target)
			if err != nil {
				status, evidence = "red", err.Error()
			} else {
				status = map[string]string{"ok": "green", "warning": "yellow", "danger": "red"}[cert.Level]
				evidence = fmt.Sprintf("%s，剩余 %d 天", cert.Note, cert.Days)
			}
		case "dns_race":
			target := strings.TrimSpace(q.Target)
			if target == "" {
				target = "www.baidu.com"
			}
			if p.DNS != "" {
				config := speedtest.DNSConfig{Host: target, Server: p.DNS}
				if strings.HasPrefix(p.DNS, "https://") {
					config.DoHURL, config.Server = p.DNS, ""
				}
				rows, err := engine.DNS(ctx, config)
				if err != nil {
					return nil, err
				}
				status = "red"
				if len(rows) > 0 && len(rows[0].IPs) > 0 {
					status = "green"
				}
				if len(rows) > 0 {
					evidence = fmt.Sprintf("%s %.2fms · %s", rows[0].Source, rows[0].Ms, strings.Join(rows[0].IPs, ", "))
				}
				break
			}
			if selected == nil || selected.DNS == nil {
				return nil, errors.New("当前网卡没有可用的 DNS 信息，请先核对网卡")
			}
			if len(selected.DNS) == 0 {
				evidence = "所选网卡没有 DNS，请核对 DHCP 或手工填写结果"
				break
			}
			ok := 0
			details := make([]string, 0, len(selected.DNS))
			for _, server := range selected.DNS {
				rows, err := engine.DNS(ctx, speedtest.DNSConfig{Host: target, Server: server})
				if err != nil || len(rows) == 0 || len(rows[0].IPs) == 0 {
					details = append(details, server+" 未返回地址")
					continue
				}
				ok++
				details = append(details, fmt.Sprintf("%s %.2fms", server, rows[0].Ms))
			}
			if ok == 0 {
				status = "red"
			} else if ok == len(details) {
				status = "green"
			}
			evidence = strings.Join(details, "；")
		case "discover":
			if selected == nil || strings.Contains(selected.IP, ":") {
				return nil, errors.New("请选择用于协议发现的 IPv4 网卡")
			}
			report, err := discovery.Run(ctx, selected.IP)
			if err != nil {
				return nil, err
			}
			if len(report.Devices) > 0 {
				status = "green"
			}
			evidence = fmt.Sprintf("发现 %d 台设备。%s", len(report.Devices), strings.Join(report.Warnings, " / "))
		case "snmp", "snmp_ddm":
			if q.Community == "" {
				return nil, errors.New("请输入 SNMP 只读团体字")
			}
			report, err := snmpaudit.Run(ctx, q.Target, q.Community)
			if err != nil {
				return nil, err
			}
			status, evidence = "green", fmt.Sprintf("SNMP 可读，读取 %d 个接口", len(report.Ports))
			if q.Action == "snmp_ddm" {
				if len(report.Optics) == 0 {
					status = "yellow"
				}
				evidence = fmt.Sprintf("返回 %d 条光模块记录 · %s", len(report.Optics), report.DDM)
			}
		case "http_check":
			raw := p.URL
			if raw == "" {
				raw = "https://" + q.Target
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
			if err != nil || req.URL.Hostname() == "" || req.URL.User != nil || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
				return nil, errors.New("请填写 HTTP 或 HTTPS 地址")
			}
			client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			resp, err := client.Do(req)
			if err != nil {
				status, evidence = "red", "网页请求未收到可用响应"
				break
			}
			defer resp.Body.Close()
			want := p.ExpectStatus
			if want == 0 {
				want = 200
			}
			evidence = fmt.Sprintf("HTTP %d，预期 %d", resp.StatusCode, want)
			status = "red"
			if resp.StatusCode == want {
				status = "green"
				if p.Match != "" {
					body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
					if err != nil {
						return nil, err
					}
					matched, _ := regexp.Match(p.Match, body)
					if !matched {
						status = "red"
						evidence += "，前 256 KiB 正文未匹配"
					}
				}
			}
		case "ping_check":
			addr, err := netip.ParseAddr(q.Target)
			if err != nil {
				ips, resolveErr := s.net.Resolve(ctx, q.Target)
				if resolveErr != nil || len(ips) == 0 {
					return nil, errors.New("无法解析 Ping 目标")
				}
				addr, _ = netip.AddrFromSlice(ips[0].IP)
			}
			if !addr.IsValid() || addr.IsMulticast() || addr.IsUnspecified() {
				return nil, errors.New("请选择单播目标")
			}
			ping := network.PingIPWithSize(ctx, addr.Unmap(), p.Size)
			if ping.Online {
				status = "green"
				evidence = fmt.Sprintf("%s 延迟 %.2f ms", addr, ping.MS)
			} else if ping.Unavailable {
				evidence = "系统未能完成 ICMP 采样"
			} else {
				status = "red"
				evidence = "未收到 ICMP 回应"
			}
		case "arp_guard":
			if selected == nil || selected.Gateway == "" {
				return nil, errors.New("请选择有 IPv4 网关的现场网卡")
			}
			evidence = "邻居表中没有当前网关记录"
			for _, row := range network.ARPNeighbors() {
				if row.IP == selected.Gateway && row.Interface == selected.Name {
					status = "green"
					evidence = "网关 " + row.IP + " · 邻居表 MAC " + row.MAC
					break
				}
			}
		case "ghost_sample":
			targets := strings.FieldsFunc(q.Target, func(r rune) bool { return r == ' ' || r == ',' || r == '，' })
			result, err := ghostloss.Run(ctx, ghostloss.Config{Targets: targets, DurationSec: 3, IntervalMS: 750}, nil, &s.net)
			if err != nil {
				return nil, err
			}
			issues := 0
			for _, frame := range result.Frames {
				for _, point := range frame.Points {
					if !point.OK {
						issues++
					}
				}
			}
			if issues == 0 && len(result.Frames) > 0 {
				status = "green"
			}
			evidence = fmt.Sprintf("%d 轮、%d 个目标，%d 次未取得成功样本", len(result.Frames), len(targets), issues)
		case "printer_check":
			for _, port := range []int{631, 9100, 515} {
				result, err := s.net.Probe(ctx, q.Target, port)
				if err == nil && result.Online && result.Detail == "端口已连接" {
					status = "green"
					evidence = fmt.Sprintf("打印服务 TCP %d 已连接", port)
					break
				}
			}
			if evidence == "" {
				evidence = "未确认 IPP、RAW 或 LPR 打印端口开放"
			}
		case "mactrace":
			project, _ := s.store.Snapshot()
			evidence = "当前现场拓扑没有此 IP 或 MAC，请到 SNMP 面板选择交换机追踪"
			for _, row := range project.Graph.Nodes {
				if row.IP == q.Target || strings.EqualFold(row.MAC, q.Target) {
					parent := project.Graph.Nodes[row.Parent]
					if row.Parent != "" && parent.Label != "" {
						status = "green"
						evidence = "已保存拓扑：" + row.Label + " → " + parent.Label
						break
					}
				}
			}
		case "cctv_check":
			raw := p.URL
			if raw == "" {
				raw = "rtsp://" + net.JoinHostPort(q.Target, "554") + "/"
			}
			result, err := cctvrtsp.Probe(ctx, cctvrtsp.Request{URL: raw, Username: q.User, Password: q.Password, Seconds: 3})
			if err != nil {
				return nil, err
			}
			if result.Packets > 0 && result.Lost == 0 {
				status = "green"
			}
			evidence = fmt.Sprintf("编码 %s，收到 %d 包，缺 %d 包", result.Codec, result.Packets, result.Lost)
		case "nvr_check":
			result, err := s.cameras.Inventory(ctx, cctv.Device{URL: "http://" + q.Target, Vendor: q.Vendor, User: q.User, Password: q.Password})
			if err != nil {
				return nil, err
			}
			if len(result.Channels) > 0 {
				status = "green"
			}
			var rows []string
			for _, c := range result.Channels {
				if c.Status == "离线" || c.Status == "offline" {
					status = "red"
				}
				rows = append(rows, c.ID+" "+c.Status)
			}
			evidence = fmt.Sprintf("读取 %d 个录像通道", len(rows))
			if len(rows) > 0 {
				evidence += " · " + strings.Join(rows, " / ")
			}
		case "scan", "port_check":
			if q.Action == "scan" && strings.Contains(q.Target, "/") {
				prefix, err := netip.ParsePrefix(q.Target)
				if err != nil || !prefix.Addr().Is4() || !prefix.Addr().IsPrivate() || prefix.Bits() < 24 || !q.Confirmed {
					return nil, errors.New("请确认本次扫描内网 /24 到 /32")
				}
				report, err := network.Scan(ctx, prefix.Masked().String())
				if err != nil {
					return nil, err
				}
				count := 0
				for _, d := range report.Devices {
					if d.State == "online" {
						count++
					}
				}
				if count > 0 {
					status = "green"
				}
				evidence = fmt.Sprintf("%s 发现 %d 台在线设备", prefix.Masked(), count)
				break
			}
			if _, err := netip.ParseAddr(q.Target); err != nil && q.Action == "scan" {
				return nil, errors.New("请输入单台设备的 IP")
			}
			ports := []int{80, 443, 554}
			if q.Action == "port_check" {
				if q.Port == 0 {
					q.Port = 443
				}
				if q.Port < 1 || q.Port > 65535 {
					return nil, errors.New("请填写 TCP 端口")
				}
				ports = []int{q.Port}
				status = "red"
			}
			var results []string
			for _, port := range ports {
				result, err := s.net.Probe(ctx, q.Target, port)
				if err != nil {
					return nil, err
				}
				results = append(results, fmt.Sprintf("TCP %d · %s", port, result.Detail))
				if result.Online && result.Detail == "端口已连接" {
					status = "green"
				} else if result.Unavailable && status != "green" {
					status = "yellow"
				}
			}
			evidence = strings.Join(results, " / ")
		default:
			return nil, errors.New("请运行对应的现场工具，或录入电脑执行结果")
		}
		if p.Note != "" {
			evidence += " · " + p.Note
		}
		return playbook.Observation{Status: status, Evidence: evidence}, nil
	}
	return nil, errors.New("未知排障树操作")
}
