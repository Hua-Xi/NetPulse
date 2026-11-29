// Package printer collects local print evidence without retrieving documents or credentials.
package printer

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse/internal/snmpaudit"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Request struct {
	Role       string `json:"role"`
	Target     string `json:"target"`
	Queue      string `json:"queue"`
	PeerOS     string `json:"peerOS"`
	PeerBits   string `json:"peerBits"`
	DevicePage string `json:"devicePage"`
	HostPage   string `json:"hostPage"`
	ClientPage string `json:"clientPage"`
	Stage      string `json:"stage"`
	Code       string `json:"code"`
}
type Evidence struct {
	KnownMAC   map[string]string `json:"-"`
	CurrentMAC map[string]string `json:"-"`
	Community  []byte            `json:"-"`
}
type Queue struct {
	Name          string `json:"name"`
	Driver        string `json:"driver"`
	DriverVersion string `json:"driverVersion"`
	DriverType    string `json:"driverType"`
	Port          string `json:"port"`
	PortType      string `json:"portType"`
	IP            string `json:"ip"`
	Number        int    `json:"number"`
	SNMP          *bool  `json:"snmp"`
	IsDefault     bool   `json:"isDefault"`
	Jobs          int    `json:"jobs"`
	OldestSeconds int    `json:"oldestSeconds"`
}
type Event struct {
	ID   int    `json:"id"`
	Time string `json:"time"`
	Code string `json:"code"`
}
type Port struct {
	Number int  `json:"number"`
	Open   bool `json:"open"`
}
type Report struct {
	OS             string   `json:"os"`
	Bits           string   `json:"bits"`
	Spooler        string   `json:"spooler"`
	ManagedDefault *bool    `json:"managedDefault"`
	Queues         []Queue  `json:"queues"`
	Events         []Event  `json:"events"`
	Ports          []Port   `json:"ports"`
	Supplies       []string `json:"supplies"`
	Findings       []string `json:"findings"`
	Matches        []GuideCase   `json:"matches"`
	Receipt        string   `json:"receipt"`
}
type RepairRequest struct {
	Action    string `json:"action"`
	Queue     string `json:"queue"`
	IP        string `json:"ip"`
	Confirmed bool   `json:"confirmed"`
}

var hexCode = regexp.MustCompile("(?i)^0x[0-9a-f]{1,8}$")

func ipOK(s string) bool {
	ip, e := netip.ParseAddr(s)
	return e == nil && ip.Zone() == "" && (ip.IsGlobalUnicast() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) && ip.String() != "255.255.255.255"
}
func value(s string) string {
	if s == "" {
		return "未记录"
	}
	return s
}
func Audit(ctx context.Context, q Request, env Evidence) (Report, error) {
	return audit(ctx, q, env, local, probePorts)
}
func audit(ctx context.Context, q Request, env Evidence, collect func(context.Context, *Report) error, probe func(context.Context, string) []Port) (Report, error) {
	r := Report{Queues: []Queue{}, Events: []Event{}, Ports: []Port{}, Supplies: []string{}, Findings: []string{}, Matches: []GuideCase{}}
	roles := map[string]string{"host": "共享主机", "client": "客户端", "direct": "IP 直连"}
	if q.Role == "" {
		q.Role = "client"
	}
	if roles[q.Role] == "" {
		return r, errors.New("请选择接法")
	}
	if q.Target != "" && !ipOK(q.Target) {
		return r, errors.New("请输入打印机的单个 IP")
	}
	if q.Code != "" && !hexCode.MatchString(q.Code) {
		return r, errors.New("错误码请填写 0x 开头的完整十六进制数")
	}
	for _, v := range []string{q.PeerOS, q.PeerBits, q.Stage, q.Queue} {
		if len(v) > 256 || strings.ContainsAny(v, "\x00\r\n") {
			return r, errors.New("现场记录过长或含有换行")
		}
	}
	for _, v := range []string{q.DevicePage, q.HostPage, q.ClientPage} {
		if v != "" && v != "未测" && v != "通过" && v != "失败" {
			return r, errors.New("测试页请选择未测、通过或失败")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if err := collect(ctx, &r); err != nil {
		r.Findings = append(r.Findings, "本机打印信息未读取完整，请到打印机属性核对")
	}
	var keys []string
	if q.Code != "" {
		keys = append(keys, q.Code)
	}
	target := q.Target
	for _, p := range r.Queues {
		if q.Queue != "" && q.Queue != p.Name {
			continue
		}
		if p.PortType == "WSD" {
			r.Findings = append(r.Findings, p.Name+" 使用 WSD 端口，脱机时请先核对面板地址")
			keys = append(keys, "WSD")
		}
		if p.SNMP != nil && *p.SNMP {
			r.Findings = append(r.Findings, p.Name+" 已启用端口 SNMP 状态查询；若能打印却报脱机，请对照面板和队列")
		}
		if p.Jobs > 0 {
			keys = append(keys, "队列卡住")
		}
		if q.Role == "direct" && q.Queue == p.Name && target == "" && ipOK(p.IP) {
			target = p.IP
		}
		if q.Role == "direct" {
			r.Findings = append(r.Findings, drift(p.IP, env)...)
		}
	}
	for _, ev := range r.Events {
		keys = append(keys, fmt.Sprint(ev.ID))
		if ev.Code != "" {
			keys = append(keys, ev.Code)
		}
	}
	if q.Role == "direct" && target != "" {
		r.Ports = probe(ctx, target)
		if len(env.Community) > 0 {
			snmpCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			defer stop()
			if cols, e := snmpaudit.WalkPrinterColumns(snmpCtx, target, env.Community, printerColumns); e == nil {
				r.Supplies = decodeMIB(cols)
			}
		}
		if len(r.Supplies) == 0 {
			r.Findings = append(r.Findings, "纸盒、卡纸和耗材暂无可用读数，请核对设备面板与只读 SNMP 设置")
		}
	}
	if q.DevicePage == "失败" {
		r.Findings = append(r.Findings, "面板自检页失败，先看纸路、耗材和机器报错")
	}
	if q.DevicePage == "通过" && q.HostPage == "失败" {
		r.Findings = append(r.Findings, "机器自检能出纸，共享主机测试失败，先查主机队列、驱动和端口")
	}
	if q.HostPage == "通过" && q.ClientPage == "失败" {
		r.Findings = append(r.Findings, "主机能出纸，先查客户端驱动和共享连接")
	}
	if ctx.Err() != nil {
		return r, ctx.Err()
	}
	r.Matches = matched(keys)
	r.Receipt = fmt.Sprintf("打印现场 · %s\n本机 %s %s，对端 %s %s\n测试页：面板 %s / 主机 %s / 客户端 %s\n故障阶段 %s；完整错误码 %s", roles[q.Role], value(r.OS), value(r.Bits), value(q.PeerOS), value(q.PeerBits), value(q.DevicePage), value(q.HostPage), value(q.ClientPage), value(q.Stage), value(q.Code))
	return r, nil
}
func drift(old string, e Evidence) []string {
	m, err := net.ParseMAC(e.KnownMAC[old])
	if err != nil {
		return nil
	}
	var moves []string
	for ip, s := range e.CurrentMAC {
		v, err := net.ParseMAC(s)
		if err == nil && v.String() == m.String() {
			if ip == old {
				return nil
			}
			if ipOK(ip) {
				moves = append(moves, ip)
			}
		}
	}
	sort.Strings(moves)
	if len(moves) == 0 {
		return nil
	}
	return []string{"队列仍指向 " + old + "，同一 MAC 现见于 " + strings.Join(moves, " / ") + "，可能是 DHCP 换了地址，请核对配置页"}
}
func probePorts(ctx context.Context, ip string) []Port {
	ports := []int{9100, 515, 631}
	ch := make(chan Port, len(ports))
	for _, p := range ports {
		go func(p int) {
			d := net.Dialer{Timeout: 900 * time.Millisecond}
			c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, fmt.Sprint(p)))
			if e == nil {
				c.Close()
			}
			ch <- Port{p, e == nil}
		}(p)
	}
	out := make([]Port, 0, 3)
	for range ports {
		out = append(out, <-ch)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}
func Repair(ctx context.Context, r RepairRequest) error {
	if !r.Confirmed {
		return errors.New("请先确认所选打印队列和操作影响")
	}
	if len(r.Queue) == 0 || len(r.Queue) > 256 || strings.ContainsAny(r.Queue, "\r\n\x00") || strings.HasPrefix(r.Queue, "\\\\") {
		return errors.New("请选择本机队列")
	}
	switch r.Action {
	case "clear_queue", "disable_snmp":
	case "rebind_wsd":
		if !ipOK(r.IP) {
			return errors.New("请输入固定的打印机 IP")
		}
	default:
		return errors.New("不支持该修复动作")
	}
	return repairLocal(ctx, r)
}
