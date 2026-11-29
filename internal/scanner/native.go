package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"netpulse/internal/envcheck"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type NativeOptions struct {
	Type    string   `json:"type"`
	Version bool     `json:"version"`
	OS      bool     `json:"os"`
	Trace   bool     `json:"trace"`
	Scripts []string `json:"scripts"`
}

func (o *NativeOptions) UnmarshalJSON(b []byte) error {
	type Fields NativeOptions
	var v Fields
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e := d.Decode(&v); e != nil {
		return e
	}
	*o = NativeOptions(v)
	return nil
}
func nativeArgs(p plan, o NativeOptions, v6 bool) ([]string, error) {
	if o.Type != "connect" && o.Type != "udp" {
		return nil, errors.New("请选择 TCP Connect 或 UDP")
	}
	a := []string{"-n", "-oX", "-", "-iL", "-", "--max-retries", "1", "--max-parallelism", strconv.Itoa(p.cfg.Concurrency), "--max-rate", strconv.Itoa(max(1, 1000/p.cfg.IntervalMS)), "--scan-delay", fmt.Sprintf("%dms", p.cfg.IntervalMS), "--max-rtt-timeout", fmt.Sprintf("%dms", p.cfg.TimeoutMS)}
	if v6 {
		a = append(a, "-6")
	}
	if p.cfg.Preset == "hosts" {
		if o.Version || o.OS || len(o.Scripts) > 0 {
			return nil, errors.New("主机发现预设不执行端口识别")
		}
		a = append(a, "-sn")
	} else {
		ns := append([]int(nil), p.tcp...)
		if len(ns) == 0 {
			return nil, errors.New("端口为空")
		}
		if o.Type == "udp" {
			a = append(a, "-sU")
		} else {
			a = append(a, "-sT")
		}
		a = append(a, "-p", portRanges(ns))
	}
	if p.cfg.ExcludePorts != "" {
		set, e := portSet(p.cfg.ExcludePorts)
		if e != nil {
			return nil, e
		}
		var ns []int
		for n := range set {
			ns = append(ns, n)
		}
		a = append(a, "--exclude-ports", portRanges(ns))
	}
	if p.cfg.NoPing {
		a = append(a, "-Pn")
	}
	if o.OS {
		a = append(a, "-O", "--osscan-limit")
	}
	if o.Trace {
		if o.Type == "connect" && p.cfg.Preset != "hosts" {
			return nil, errors.New("Nmap 的 TCP Connect 扫描不支持 traceroute")
		}
		a = append(a, "--traceroute")
	}
	if o.Version {
		a = append(a, "-sV", "--version-light")
	}
	seen := map[string]bool{}
	var scripts []string
	for _, id := range o.Scripts {
		switch id {
		case "http-title", "ssl-cert", "snmp-info", "smb-os-discovery":
		default:
			return nil, errors.New("脚本不在资产盘点白名单")
		}
		if !seen[id] {
			seen[id] = true
			scripts = append(scripts, id)
		}
	}
	if len(scripts) > 0 {
		a = append(a, "--script", strings.Join(scripts, ","), "--script-timeout", "10s")
	}
	return a, nil
}

type limitedOutput struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (w *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	left := w.limit - w.Len()
	if n > left {
		w.overflow = true
		p = p[:left]
	}
	w.Buffer.Write(p)
	return n, nil
}

type nativeExec func(context.Context, string, []string, string) ([]byte, error)

func executeNmap(ctx context.Context, path string, args []string, input string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = filepath.Dir(path)
	cmd.Stdin = strings.NewReader(input)
	cmd.WaitDelay = time.Second
	for _, s := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(s), "NMAPDIR=") {
			cmd.Env = append(cmd.Env, s)
		}
	}
	stdout, stderr := &limitedOutput{limit: MaxBytes}, &limitedOutput{limit: 2048}
	// Wrap the writer to avoid bytes.Buffer.ReadFrom bypassing the byte limit.
	cmd.Stdout = struct{ io.Writer }{stdout}
	cmd.Stderr = struct{ io.Writer }{stderr}
	if e := cmd.Run(); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("Nmap 未完成，检查权限与 Npcap：%s %s", e, clean(stderr.String()))
	}
	if stdout.overflow {
		return nil, errors.New("Nmap XML 超过 6 MiB，请缩小一次核验范围")
	}
	return stdout.Bytes(), nil
}
func Native(ctx context.Context, c BatchConfig, o NativeOptions) (Report, error) {
	p, e := envcheck.NmapPath()
	if e != nil {
		return Report{}, e
	}
	return runNative(ctx, p, c, o, executeNmap)
}
func runNative(ctx context.Context, path string, c BatchConfig, o NativeOptions, run nativeExec) (Report, error) {
	p, e := resolvePlan(ctx, c)
	if e != nil {
		return Report{}, e
	}
	r, e := newReport("本机原生 Nmap")
	if e != nil {
		return r, e
	}
	r.Scope = p.scope() + "/" + o.Type
	start := time.Now()
	for _, v6 := range []bool{false, true} {
		var targets []string
		allowed := map[string]bool{}
		for _, t := range p.targets {
			if netip.MustParseAddr(t.ip).Is6() == v6 {
				targets = append(targets, t.ip)
				allowed[t.ip] = true
			}
		}
		if len(targets) == 0 {
			continue
		}
		a, e := nativeArgs(p, o, v6)
		if e != nil {
			return Report{}, e
		}
		raw, e := run(ctx, path, a, strings.Join(targets, "\n")+"\n")
		if e != nil {
			return Report{}, e
		}
		v, e := ImportXML(ctx, string(raw))
		if e != nil {
			return Report{}, e
		}
		for _, h := range v.Hosts {
			if !allowed[h.Address] {
				return Report{}, errors.New("XML 返回计划外地址")
			}
			r.Hosts = append(r.Hosts, h)
		}
	}
	r.ElapsedSeconds = time.Since(start).Seconds()
	return r, nil
}
