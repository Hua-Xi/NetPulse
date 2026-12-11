// netpulse-cli exposes the same bounded engines as the desktop for real-machine
// regression. A completed probe is not a guarantee that its target responded.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"netpulse/internal/datadir"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"netpulse/internal/ai"
	"netpulse/internal/diag"
	"netpulse/internal/envcheck"
	"netpulse/internal/mtr"
	"netpulse/internal/ping"
	"netpulse/internal/probeops"
	"netpulse/internal/session"
	"netpulse/internal/storage"
)

const version = "1.6.7"

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func usage(w io.Writer) {
	fmt.Fprintln(w, `NetPulse `+version+` — Windows 网络诊断
用法: netpulse-cli <env|ping|tcping|http|udp|dns|mtu|size|sweep|mtr|monitor|netcard|ai-tools|scan|discover|inventory|toolbox|baseline|project|ipam|blame|radar|snmp|perf|traffic|cctv|cctv-batch|nvr|printer|mystery|mactrace|speedtest|ssl|handover|wifi|firewall|heal|fiber|serve|blackbox|switch|capture|playbook|version> [参数]
  各子命令 -h 查看完整参数。参数必须写在位置目标之前，推荐使用 -target。
示例:
  netpulse-cli switch manual -vendor h3c -q VLAN
  netpulse-cli cctv-batch -file cameras.json
  netpulse-cli radar -interface 7 -seconds 5 -dhcp
  netpulse-cli snmp -target 192.0.2.2 -community public
  netpulse-cli ping -target 127.0.0.1 -count 5 -interval 50
  netpulse-cli tcping -target 127.0.0.1 -port 443
  netpulse-cli http -target https://example.com -keyword Example
  netpulse-cli dns -target 192.168.1.1 -dns-name example.com
  netpulse-cli mtu -target 192.168.1.1 -min 576 -max 1500
  netpulse-cli size -target 192.168.1.1 -start-size 32 -end-size 1472 -step 128
  netpulse-cli sweep -targets 192.168.1.0/24 -concurrency 32
  netpulse-cli mtr -target 192.168.1.1 -count 3
  输出为 JSON；-stream 提供逐秒 JSONL 快照，Ctrl+C 停止并输出最终快照。
  -export report.html -format html 可导出 CSV / JSON / 离线 HTML。`)
}
func homeDir() string { return storage.ActiveDir(datadir.Current().Path) }
func run(args []string, out, errout io.Writer) error {
	if len(args) == 0 {
		usage(out)
		return nil
	}
	command := args[0]
	if command == "printer" || command == "mystery" || (command == "inventory" && len(args) > 1 && args[1] == "timeline") {
		return officeCLI(command, args[1:], out, errout)
	}
	if command == "heal" || command == "fiber" {
		err := field060(command, args[1:], out, errout)
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if command == "mactrace" || command == "speedtest" || command == "ssl" {
		err := field080CLI(command, args[1:], out, errout)
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if command == "handover" || command == "wifi" || command == "firewall" {
		return release070CLI(command, args[1:], out, errout)
	}
	if command == "cctv-batch" {
		return cameraCLI(args[1:], os.Stdin, out, errout)
	}
	if command == "playbook" {
		return playbookCLI(args[1:], out, errout)
	}
	if command == "switch" || command == "capture" {
		return consoleCLI(command, args[1:], out, errout)
	}
	if command == "nvr" {
		return nvrCLI(args[1:], out, errout)
	}
	if command == "serve" || command == "blackbox" {
		return onsiteCLI(command, args[1:], out, errout)
	}
	if command == "perf" || command == "traffic" || command == "cctv" {
		return betaCLI(command, args[1:], out, errout)
	}
	if command == "radar" || command == "snmp" {
		return auditCLI(command, args[1:], out, errout)
	}
	if command == "-h" || command == "--help" || command == "help" {
		usage(out)
		return nil
	}
	if command == "discover" || command == "inventory" {
		return fieldCLI(command, args[1:], out, errout)
	}
	if command == "toolbox" || command == "baseline" {
		return releaseCLI(command, args[1:], out, errout)
	}
	if command == "project" || command == "ipam" || command == "blame" {
		return siteCLI(command, args[1:], out, errout)
	}
	if command == "scan" {
		return scanCLI(args[1:], out, errout)
	}
	if command == "ai-tools" {
		return json.NewEncoder(out).Encode(ai.NewRegistry(nil, nil).List())
	}
	if command == "version" {
		fmt.Fprintln(out, version)
		return nil
	}
	if command == "netcard" || command == "monitor" {
		return readOnlyAlpha(command, args[1:], out, errout)
	}
	switch command {
	case "env", "ping", "tcping", "http", "udp", "dns", "mtu", "size", "sweep", "mtr":
	default:
		return fmt.Errorf("未知子命令 %q；使用 -h 查看帮助", command)
	}
	f := flag.NewFlagSet(command, flag.ContinueOnError)
	f.SetOutput(errout)
	target := f.String("target", "", "目标 IP / 主机名；HTTP 填写完整 URL")
	count := f.Int("count", 4, "包数 / MTR 轮数；0 为持续（Size Sweep 须为 1–100）")
	interval := f.Int("interval", 1000, "发包间隔毫秒，50–60000；MTR 为轮次间隔")
	timeout := f.Int("timeout", 1000, "单包超时毫秒，100–5000")
	size := f.Int("size", 32, "ICMP 载荷字节，1–65500")
	port := f.Int("port", 0, "TCP/UDP/DNS 目标端口（默认 80 / 7 / 53）")
	ttl := f.Int("ttl", 64, "ICMP TTL / IPv6 Hop Limit，1–255")
	tos := f.Int("tos", 0, "IPv4 TOS 字节，0–255")
	dscp := f.Int("dscp", -1, "DSCP，0–63；设置后转换为 TOS=DSCP<<2")
	df := f.Bool("df", false, "IPv4 DF 禁止分片")
	source := f.String("source", "", "指定本机源 IP，可包含 IPv6 区域编号")
	reverse := f.Bool("reverse-dns", false, "对探测地址进行反向 DNS")
	auto := f.Bool("auto-tcp", false, "连续 3 次 ICMP 超时后试探 80/443/22/3389")
	fallbackAfter := f.Int("fallback-after", 3, "触发辅助 TCP 甄别的连续 ICMP 超时次数")
	fallbackPorts := f.String("fallback-ports", "80,443,22,3389", "辅助 TCP 端口，逗号分隔，最多 8 个")
	keyword := f.String("keyword", "", "HTTP 响应正文关键词，最多读取 1MiB")
	dnsName := f.String("dns-name", "example.com", "DNS 查询名称")
	dnsType := f.String("dns-type", "A", "DNS 查询类型 A / AAAA")
	payload := f.String("payload", "NetPulse", "UDP 探测载荷；无响应不等于端口关闭")
	dnsMode := f.Bool("dns", false, "udp 子命令使用 DNS 协议")
	minMTU := f.Int("min", 576, "Path MTU 二分下界（含 IPv4/ICMP 头）")
	maxMTU := f.Int("max", 1500, "Path MTU 二分上界，最多 9000")
	startSize := f.Int("start-size", 32, "Size Sweep 载荷起点")
	endSize := f.Int("end-size", 1472, "Size Sweep 载荷终点，最大 8972")
	step := f.Int("step", 128, "Size Sweep 载荷递增步长")
	targets := f.String("targets", "", "批量目标 CIDR / IPv4 范围 / 多行 IP，最多 4096")
	concurrency := f.Int("concurrency", 32, "批量并发，1–64")
	mode := f.String("mode", "ip", "sweep 模式 ip / size")
	maxHops := f.Int("max-hops", 30, "MTR 最大跳数，1–64")
	dataDir := f.String("data-dir", homeDir(), "历史记录目录")
	noHistory := f.Bool("no-history", false, "不写入 SQLite 历史")
	exportPath := f.String("export", "", "报告保存路径")
	format := f.String("format", "json", "报告格式 json / csv / html")
	stream := f.Bool("stream", false, "每秒输出实时 JSONL 快照")
	if err := f.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if len(f.Args()) > 1 {
		return errors.New("只接受一个位置目标，多目标请用 -targets")
	}
	if len(f.Args()) == 1 {
		if *target != "" {
			return errors.New("不能重复指定目标")
		}
		*target = f.Args()[0]
	}
	if *dscp < -1 {
		return errors.New("DSCP 必须为 0–63（-1 为未设置）")
	}
	if *dscp >= 0 {
		if *dscp > 63 {
			return errors.New("DSCP 必须为 0–63")
		}
		*tos = *dscp << 2
	}
	ports := []int{}
	for _, value := range strings.Split(*fallbackPorts, ",") {
		n, e := strconv.Atoi(strings.TrimSpace(value))
		if e != nil || n < 1 || n > 65535 {
			return errors.New("辅助 TCP 端口必须为 1–65535 的整数")
		}
		ports = append(ports, n)
	}
	if len(ports) > 8 {
		return errors.New("辅助 TCP 端口最多 8 个")
	}
	if command == "env" {
		return json.NewEncoder(out).Encode(envcheck.Check(*dataDir))
	}
	if *exportPath != "" && *format != "json" && *format != "csv" && *format != "html" {
		return errors.New("导出格式必须为 json / csv / html")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var store *storage.Store
	if !*noHistory {
		var err error
		store, err = storage.Open(filepath.Join(*dataDir, "history.db"))
		if err != nil {
			fmt.Fprintln(errout, "历史记录不可用，继续运行：", err)
		} else {
			defer store.Close()
		}
	}
	m := session.New(context.Background(), store)
	defer m.Close()
	var id string
	var err error
	switch command {
	case "mtu":
		id, err = m.StartMTU(probeops.MTUConfig{Target: *target, MinMTU: *minMTU, MaxMTU: *maxMTU, TimeoutMS: *timeout, Source: *source})
	case "size":
		id, err = m.StartSizeSweep(probeops.SizeConfig{Target: *target, StartSize: *startSize, EndSize: *endSize, Step: *step, Count: *count, TimeoutMS: *timeout, IntervalMS: *interval, Source: *source})
	case "sweep":
		if *mode == "size" {
			id, err = m.StartSizeSweep(probeops.SizeConfig{Target: *target, StartSize: *startSize, EndSize: *endSize, Step: *step, Count: *count, TimeoutMS: *timeout, IntervalMS: *interval, Source: *source})
		} else if *mode == "ip" {
			if *targets == "" {
				*targets = *target
			}
			id, err = m.StartSweep(probeops.SweepConfig{Targets: *targets, Concurrency: *concurrency, TimeoutMS: *timeout, Source: *source})
		} else {
			return errors.New("sweep -mode 必须为 ip / size")
		}
	case "mtr":
		id, err = m.StartMTR(mtr.Config{Target: *target, Count: *count, IntervalMS: *interval, TimeoutMS: *timeout, MaxHops: *maxHops, Size: *size, Source: *source})
	default:
		protocol := map[string]string{"ping": "icmp", "tcping": "tcp", "http": "http", "udp": "udp", "dns": "dns"}[command]
		if *dnsMode && command == "udp" {
			protocol = "dns"
		}
		id, err = m.StartPing(ping.Config{Target: *target, Protocol: protocol, Port: *port, Count: *count, IntervalMS: *interval, TimeoutMS: *timeout, Size: *size, TTL: *ttl, TOS: *tos, DF: *df, Source: *source, ReverseDNS: *reverse, AutoTCPFallback: *auto, FallbackAfter: *fallbackAfter, FallbackPorts: ports, Keyword: *keyword, DNSName: *dnsName, DNSType: *dnsType, UDPPayload: *payload})
	}
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- m.Wait(context.Background(), id) }()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	interrupt := ctx.Done()
	for waiting := true; waiting; {
		select {
		case err = <-done:
			waiting = false
		case <-interrupt:
			_ = m.Stop(id)
			interrupt = nil
		case <-ticker.C:
			if *stream {
				s, e := m.Get(id)
				if e == nil {
					if e = json.NewEncoder(out).Encode(s); e != nil {
						_ = m.Stop(id)
						return e
					}
				}
			}
		}
	}
	if err != nil {
		return err
	}
	result, err := m.Get(id)
	if err != nil {
		return err
	}
	if *exportPath != "" {
		var content []byte
		switch *format {
		case "csv":
			content, err = diag.ExportCSV(result)
		case "html":
			content, err = diag.ExportHTML(result)
		default:
			content, err = diag.ExportJSON(result)
		}
		if err != nil {
			return err
		}
		if err = os.WriteFile(*exportPath, content, 0600); err != nil {
			return err
		}
	}
	encoder := json.NewEncoder(out)
	if !*stream {
		encoder.SetIndent("", "  ")
	}
	if err = encoder.Encode(result); err != nil {
		return err
	}
	if result.State == "failed" {
		return errors.New(result.Error)
	}
	return nil
}
