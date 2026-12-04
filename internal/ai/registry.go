// Package ai connects explicitly registered diagnostics to model providers.
package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"netpulse/internal/probeops"
	"netpulse/internal/scanner"
	"netpulse/internal/switchcli"
	"netpulse/internal/toolbox"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type Risk string

const (
	ReadOnly Risk = "read_only"
	HighLoad Risk = "high_load"
	Mutating Risk = "mutating"
)

type Object = map[string]any
type Executor func(context.Context, Object) (Result, error)
type Result struct {
	Data      any
	Page      string
	SessionID string
}
type DataProvider interface {
	Read(context.Context, string) (any, error)
}
type ProbeExecutor interface {
	Measure(context.Context, string, Object) (Result, error)
}
type Tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Risk        Risk   `json:"risk"`
	Schema      Object `json:"parameters"`
	Page        string `json:"page"`
	execute     Executor
}
type ToolRegistry struct {
	mu    sync.RWMutex
	tools map[string]Tool
}

func isHealTool(name string) bool {
	switch name {
	case "heal_flush_dns", "heal_renew_dhcp", "heal_clear_arp", "heal_disable_stale_proxy", "heal_switch_dns", "heal_set_metric", "heal_apply_nic_guarded":
		return true
	}
	return false
}
func (r *ToolRegistry) Register(t Tool, exec Executor) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tools == nil {
		r.tools = map[string]Tool{}
	}
	if err := validateSchema(t.Schema); err != nil {
		return err
	}
	needsExecutor := t.Risk != Mutating || t.Name == "send_wol" || t.Name == "run_switch_command" || isHealTool(t.Name)
	if (t.Name == "send_wol" || t.Name == "run_switch_command" || isHealTool(t.Name)) && t.Risk != Mutating {
		return errors.New("此工具必须逐次批准")
	}
	if t.Name == "" || t.Schema == nil || r.tools[t.Name].Name != "" || (needsExecutor && exec == nil) || (t.Risk != ReadOnly && t.Risk != HighLoad && t.Risk != Mutating) {
		return errors.New("工具注册无效")
	}
	if needsExecutor {
		t.execute = exec
	}
	r.tools[t.Name] = t
	return nil
}
func (r *ToolRegistry) List() []Tool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Tool, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
func NewRegistry(data DataProvider, probes ProbeExecutor) *ToolRegistry {
	r := &ToolRegistry{tools: map[string]Tool{}}
	for _, entry := range []struct {
		name, desc, page string
		risk             Risk
	}{
		{"compare_scan_matrix", "对比操作员已勾选的 2–8 条快照", "matrix", ReadOnly}, {"get_topology_state", "读取本机已保存的拓扑证据与待核对区域", "topology", ReadOnly}, {"compare_health_baseline", "对照已保存的健康基线", "baseline", ReadOnly}, {"get_local_ports", "读取本机端口与进程名", "toolbox", ReadOnly}, {"send_wol", "向指定 MAC 发送一次本地唤醒报文，必须人工批准", "toolbox", Mutating},
		{"run_printer_audit", "只读检查本机打印与共享情况", "printer", ReadOnly},
		{"run_office_mystery", "只读检查共享策略、网络节能、双栈与联网状态", "office", ReadOnly},
		{"get_switch_context", "查看当前 SSH/串口连接的设备、厂商和会话编号，配置前先调用", "switchcli", ReadOnly},
		{"run_switch_command", "当前交换机的常规配置，最多 30 行。逐行展示，等用户批准后下发。路由及 OSPF 调整后先验证通断，不自动保存。", "switchcli", Mutating},
		{"get_heal_plans", "查看本机离线修复建议和对应的 planId", "home", ReadOnly},
		{"heal_flush_dns", "清除本机 DNS 缓存", "home", Mutating},
		{"heal_renew_dhcp", "在指定网卡上重新申请 DHCP 租约", "home", Mutating},
		{"heal_clear_arp", "清理指定网卡未能解析的 ARP 项", "home", Mutating},
		{"heal_disable_stale_proxy", "停用已验证失效的本机代理，保留设置供撤销", "home", Mutating},
		{"heal_switch_dns", "备份并临时切换指定网卡 IPv4 DNS，30 秒内未确认自动恢复", "home", Mutating},
		{"heal_set_metric", "调整指定网卡跃点数，30 秒内未确认自动恢复", "home", Mutating},
		{"heal_apply_nic_guarded", "应用当前已列出的 DHCP 或办公网修复建议，30 秒内未确认自动恢复", "home", Mutating},
		{"run_switch_inspect", "读取已连接交换机的接口、光模块、MAC、ARP 或日志", "switchcli", ReadOnly},
		{"get_switch_tdr", "查看当前会话已有的线缆测距结果", "switchcli", ReadOnly},
		{"get_env_and_nics", "读取本机环境、接口和网关", "environment", ReadOnly},
		{"get_routes_and_metrics", "读取本机路由与接口 Metric", "netcard", ReadOnly},
		{"get_lan_measurements", "读取本机最新的内网带宽及满载 RTT、业务熔断、分段丢包与 NVR 码流诊断摘要", "perf", ReadOnly},
		{"get_monitor_state_and_events", "读取监控状态、近期事件和打点", "monitor", ReadOnly},
		{"run_l2_discovery", "在操作者选定的网卡执行一次三秒本地组播发现", "scanner", ReadOnly},
		{"get_asset_inventory", "读取本地资产台账、分组与信任状态", "scanner", ReadOnly},
		{"diff_latest_scan", "读取最近扫描与信任基线的差异", "scanner", ReadOnly},
		{"get_recent_scans", "读取最近的本地资产核验及导入记录", "scanner", ReadOnly},
		{"run_port_scan", "核验资产页选定的 TCP 服务。批量参数 target 和 ports 原样引用选定范围，最多 16 台；单个服务可使用 port。每次须人工确认", "scanner", HighLoad},
		{"get_recent_history", "查看最近的探测会话与摘要", "history", ReadOnly},
		{"run_packet_capture", "在指定本机网卡采集五秒，仅返回包数及异常计数", "capture", ReadOnly},
		{"run_traffic", "统计本机接口吞吐和进程连接，采样两秒", "traffic", ReadOnly}, {"run_cctv_audit", "使用已保存凭据采样用户指定的一路 RTSP 视频，地址须省略凭据与查询串", "cctv", ReadOnly},
		{"run_l2_radar", "读取选择网卡上的五秒二层统计", "radar", ReadOnly}, {"run_snmp_audit", "使用已保存的只读团体名检查指定交换机的端口和传感器", "snmp", ReadOnly},
		{"run_blame", "单目标网络与业务分层诊断", "blame", ReadOnly}, {"run_ping", "四次 ICMP 往返测量", "ping", ReadOnly}, {"run_tcping", "测量指定服务端口的 TCP 握手", "ping", ReadOnly},
		{"run_http_ping", "对指定 HTTP(S) URL 取一次响应计时", "ping", ReadOnly},
		{"run_udp_dns_ping", "向指定服务发一次 UDP 或 DNS 请求", "ping", ReadOnly},
		{"run_mtu_probe", "探测指定路径的 IPv4 MTU", "mtu", ReadOnly}, {"run_mtr", "逐跳测量一轮路径，最多 16 跳", "mtr", ReadOnly},
		{"run_ip_sweep", "测量明确指定的最多 64 个地址，最多 4 个并发", "sweep", HighLoad},
		{"run_size_sweep", "按 32 至 1400 字节递增测量单一目标", "size", HighLoad},
		{"run_burst_ping", "向单一目标同时发出四个 1400B ICMP 包", "ping", HighLoad},
		{"propose_nic_ip_or_metric_change", "生成网卡改动方案，交由用户在网卡管家核对与确认", "netcard", Mutating},
	} {
		name := entry.name
		props := Object{}
		req := []string{}
		field := func(key string, rule Object, required bool) {
			props[key] = rule
			if required {
				req = append(req, key)
			}
		}
		str := func(desc string) Object { return Object{"type": "string", "description": desc} }
		switch {
		case isHealTool(name):
			field("interface", Object{"type": "integer", "minimum": 1, "maximum": 2147483647}, true)
			field("planId", str("本机当前修复建议中的精确 ID"), true)
		case name == "run_switch_command":
			field("session", str("get_switch_context 返回的会话编号"), true)
			field("device", str("当前设备地址或串口名"), true)
			field("vendor", Object{"type": "string", "enum": []string{"huawei", "h3c", "ruijie", "cisco"}}, true)
			field("commands", str("以换行分隔的一组命令，最多 30 行，支持 VLAN、Trunk、PoE、静态路由、OSPF、VLANIF、LACP、ACL、NTP 和日志。切换配置上下文前先退回上一级，最后回初始视图，不执行 save"), true)
		case name == "run_switch_inspect":
			field("vendor", Object{"type": "string", "enum": []string{"huawei", "h3c", "ruijie", "cisco"}}, true)
			field("task", Object{"type": "string", "enum": []string{"interfaces", "optics", "mac", "arp", "logs"}}, true)
		case name == "send_wol":
			field("mac", str("要唤醒的设备 MAC"), true)
		case entry.risk == Mutating:
			field("plan", str("网卡、现状、拟设 IP 或 Metric、理由与还原步骤"), true)
		case name == "run_l2_radar" || name == "run_packet_capture":
			field("interface", Object{"type": "integer", "minimum": 1, "maximum": 2147483647}, true)
		case name == "run_printer_audit":
			field("role", Object{"type": "string", "enum": []string{"client", "host", "direct"}}, false)
			field("target", str("操作员指定的直连打印机 IP"), false)
			field("code", str("打印报错的完整十六进制码"), false)
		case name == "run_office_mystery":
			field("mode", Object{"type": "string", "enum": []string{"all", "smb", "ipv6", "power", "ncsi"}}, false)
			field("target", str("操作员指定的共享主机或域名"), false)
		case name == "run_l2_discovery" || name == "run_traffic":
		case strings.HasPrefix(name, "run_"):
			field("target", str("用户指定的完整目标或其脱敏别名"), true)
			if name == "run_port_scan" || name == "run_tcping" || name == "run_udp_dns_ping" {
				field("port", Object{"type": "integer", "minimum": 1, "maximum": 65535}, name == "run_tcping")
			}
			if name == "run_port_scan" {
				field("ports", str("资产页固定的常用 TCP 端口列表，批量时使用"), false)
			}
			if name == "run_udp_dns_ping" {
				field("protocol", Object{"type": "string", "enum": []string{"udp", "dns"}}, false)
			}
		}
		t := Tool{Name: name, Description: entry.desc, Page: entry.page, Risk: entry.risk, Schema: Object{"type": "object", "properties": props, "required": req, "additionalProperties": false}}
		err := r.Register(t, func(ctx context.Context, a Object) (Result, error) {
			if strings.HasPrefix(name, "get_") || name == "diff_latest_scan" || strings.HasPrefix(name, "compare_") {
				if data == nil {
					return Result{}, errors.New("数据源未连接")
				}
				v, e := data.Read(ctx, name)
				return Result{Data: v, Page: t.Page}, e
			}
			if probes == nil {
				return Result{}, errors.New("探测引擎未连接")
			}
			return probes.Measure(ctx, name, a)
		})
		if err != nil {
			panic(err)
		}
	}
	return r
}
func (r *ToolRegistry) check(name string, raw string) (Tool, Object, error) {
	r.mu.RLock()
	t, ok := r.tools[name]
	r.mu.RUnlock()
	if !ok {
		return t, nil, errors.New("请求的工具未注册")
	}
	var a Object
	if len(raw) > argumentLimit(name) || json.Unmarshal([]byte(raw), &a) != nil || a == nil {
		return t, nil, errors.New("工具参数不是有效 JSON 对象")
	}
	props := t.Schema["properties"].(Object)
	for _, k := range t.Schema["required"].([]string) {
		if a[k] == nil {
			return t, nil, errors.New("缺少必填工具参数")
		}
	}
	for k, v := range a {
		rule, ok := props[k].(Object)
		if !ok {
			return t, nil, errors.New("工具参数不在白名单中")
		}
		switch rule["type"] {
		case "string":
			val, ok := v.(string)
			isCommand := name == "run_switch_command" && k == "commands"
			limit := 2048
			if isCommand {
				limit = 6000
			}
			if !ok || strings.TrimSpace(val) == "" || len(val) > limit || strings.ContainsAny(val, "\x00\r\n") && k != "plan" && !isCommand {
				return t, nil, errors.New("工具字符串参数无效")
			}
			if name == "run_cctv_audit" && (!strings.HasPrefix(val, "rtsp://") || strings.ContainsAny(val, "@?#")) {
				return t, nil, errors.New("请提供无凭据、无查询串的 RTSP 地址")
			}
			if choices, ok := rule["enum"].([]string); ok {
				found := false
				for _, item := range choices {
					if val == item {
						found = true
					}
				}
				if !found {
					return t, nil, errors.New("未知选项")
				}
			}
		case "integer":
			n, ok := v.(float64)
			if !ok || n != float64(int(n)) || n < float64(rule["minimum"].(int)) || n > float64(rule["maximum"].(int)) {
				return t, nil, errors.New("工具数值参数越界")
			}
		default:
			return t, nil, errors.New("不支持的参数类型")
		}
	}
	if name == "run_switch_command" {
		if _, err := switchcli.ConfigLines(a["vendor"].(string), a["commands"].(string)); err != nil {
			return t, nil, err
		}
	}
	if name == "run_port_scan" {
		if (a["ports"] == nil) == (a["port"] == nil) {
			return t, nil, errors.New("请选择单一端口或已选定批量端口列表")
		}
		if ps, ok := a["ports"].(string); ok {
			hosts, e := probeops.ParseTargets(a["target"].(string))
			if e != nil || len(hosts) > 16 {
				return t, nil, errors.New("批量复核最多 16 个明确地址")
			}
			if !scanner.CommonAIPorts(ps) {
				return t, nil, errors.New("不是受支持的常用端口列表")
			}
		}
	}
	if name == "send_wol" {
		if _, e := toolbox.Magic(a["mac"].(string)); e != nil {
			return t, nil, e
		}
	}
	if name == "run_ip_sweep" {
		hosts, e := probeops.ParseTargets(a["target"].(string))
		if e != nil || len(hosts) > 64 {
			return t, nil, errors.New("AI 批量测量须为有效的 1–64 个地址")
		}
	}
	return t, a, nil
}

// Only user-selected exact endpoints are eligible for unattended read-only
// measurements. A tool response can never enlarge this scope.
func inScope(name string, a Object, scope []string) bool {
	target, ok := a["target"].(string)
	if !ok {
		return true
	}
	sought := target
	if name == "run_tcping" || name == "run_udp_dns_ping" {
		port := 53
		if a["protocol"] == "udp" {
			port = 7
		}
		if v, ok := a["port"].(float64); ok {
			port = int(v)
		}
		sought = net.JoinHostPort(target, strconv.Itoa(port))
	}
	for _, entry := range scope {
		if entry == sought {
			return true
		}
	}
	if name == "run_http_ping" {
		u, e := url.Parse(target)
		if e == nil && u.User == nil && u.Port() == "" && (u.Path == "" || u.Path == "/") && u.RawQuery == "" && u.Fragment == "" {
			for _, entry := range scope {
				if entry == u.Hostname() {
					return true
				}
			}
		}
	}
	return false
}

func argumentLimit(name string) int {
	if name == "run_switch_command" {
		return 8192
	}
	return 4096
}
