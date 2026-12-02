package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"netpulse/internal/ghostloss"
	"netpulse/internal/mtr"
	"netpulse/internal/ping"
	"netpulse/internal/playbook"
	"netpulse/internal/scanner"
	"netpulse/internal/speedtest"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (a *App) SaveBranchDraft(raw string) (string, error) {
	t, e := playbook.UpdateTree(a.ctx, a.store, []byte(raw))
	return t.Name, e
}
func (a *App) TryBranchCard(raw, target string, index int, scopeConfirmed bool) (playbook.Observation, error) {
	var n playbook.Node
	if len(raw) > 32768 {
		return playbook.Observation{}, errors.New("卡片太大")
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&n); e != nil || !json.Valid([]byte(raw)) || n.Type != "probe" {
		return playbook.Observation{}, errors.New("请先选好自动检查工具")
	}
	n.Routes = []playbook.Route{{Next: "done"}}
	return a.executeCard(n, target, index, scopeConfirmed)
}
func (a *App) RunScopedBranchProbe(name, id, target string, index int, scopeConfirmed bool) (playbook.Observation, error) {
	t, e := a.branchTree(name)
	if e != nil {
		return playbook.Observation{}, e
	}
	for _, n := range t.Nodes {
		if n.ID == id && n.Type == "probe" {
			return a.executeCard(n, target, index, scopeConfirmed)
		}
	}
	return playbook.Observation{}, errors.New("没有找到自动检查卡片")
}
func (a *App) executeCard(n playbook.Node, target string, index int, confirmed bool) (playbook.Observation, error) {
	if e := n.ValidateCard(); e != nil {
		return playbook.Observation{}, e
	}
	var p playbook.Params
	if n.Params != nil {
		p = *n.Params
	}
	if p.Target != "" {
		target = p.Target
	}
	if n.Action == "scan" && strings.Contains(target, "/") && !confirmed {
		return playbook.Observation{}, errors.New("请确认本次扫描网段")
	}
	job, end, e := a.fieldJobs.begin(a.ctx, "branch-playbook")
	if e != nil {
		return playbook.Observation{}, e
	}
	defer end()
	sec := p.TimeoutSec
	if sec == 0 {
		sec = 25
	}
	ctx, cancel := context.WithTimeout(job, time.Duration(sec)*time.Second)
	defer cancel()
	level, detail := a.cardMeasure(ctx, n.Action, target, index, p)
	if job.Err() != nil {
		return playbook.Observation{}, job.Err()
	}
	if ctx.Err() != nil {
		level, detail = "yellow", "这步超时，请检查目标再重测"
	}
	if p.Note != "" {
		detail += " · " + p.Note
	}
	return n.Follow(level, detail)
}
func (a *App) cardMeasure(ctx context.Context, action, target string, index int, p playbook.Params) (string, string) {
	fail := func(e error) (string, string) { return "yellow", e.Error() }
	switch action {
	case "health", "dhcp_rogue", "cloud_check", "radar", "discover", "snmp":
		return a.branchMeasure(ctx, action, target, index)
	case "scan":
		if !strings.Contains(target, "/") {
			return a.branchMeasure(ctx, action, target, index)
		}
		sub, e := netip.ParsePrefix(target)
		if e != nil || !sub.Addr().Is4() || !sub.Addr().IsPrivate() || sub.Bits() < 24 {
			return "yellow", "网段限内网 /24 至 /32"
		}
		r, e := scanner.RunBatchWithHistory(ctx, scanner.BatchConfig{Targets: sub.Masked().String(), Preset: "hosts", Concurrency: 8, TimeoutMS: 500}, nil, a.store.KnownOnline)
		if e != nil {
			return fail(e)
		}
		up := 0
		for _, h := range r.Hosts {
			if h.State == "up" {
				up++
			}
		}
		if up == 0 {
			return "yellow", "未收到在线回应"
		}
		return "green", fmt.Sprintf("%s 发现 %d 台在线设备", sub.Masked(), up)
	case "port_check":
		port := p.Port
		if port == 0 {
			port = 443
		}
		d := net.Dialer{Timeout: 4 * time.Second}
		c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(target, strconv.Itoa(port)))
		if e != nil {
			return "red", fmt.Sprintf("%s TCP %d 未连接：%v", target, port, e)
		}
		c.Close()
		return "green", fmt.Sprintf("%s TCP %d 已连通", target, port)
	case "ping_check":
		r := ping.Probe(ctx, ping.Config{Target: target, Protocol: "icmp", Size: p.Size, Count: 1, TimeoutMS: 1500}, 1)
		if r.Status != "success" {
			return "red", "未收到回应：" + r.Error
		}
		return "green", fmt.Sprintf("%s 延迟 %.2f ms", target, r.RTTMs)
	case "ssl_check":
		cert, e := speedtest.SSL(ctx, target)
		if e != nil {
			return fail(e)
		}
		return map[string]string{"ok": "green", "warning": "yellow", "danger": "red"}[cert.Level], fmt.Sprintf("%s，剩余 %d 天", cert.Note, cert.Days)
	case "http_check":
		raw := p.URL
		if raw == "" {
			raw = "https://" + target
		}
		req, e := http.NewRequestWithContext(ctx, "GET", raw, nil)
		if e != nil || req.URL.User != nil || req.URL.Host == "" {
			return "yellow", "请填写 HTTP 或 HTTPS 地址"
		}
		client := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		resp, e := client.Do(req)
		if e != nil {
			return fail(e)
		}
		defer resp.Body.Close()
		want := p.ExpectStatus
		if want == 0 {
			want = 200
		}
		desc := fmt.Sprintf("HTTP %d，预期 %d", resp.StatusCode, want)
		if resp.StatusCode != want {
			return "red", desc
		}
		if p.Match != "" {
			b, e := io.ReadAll(io.LimitReader(resp.Body, 262144))
			if e != nil {
				return fail(e)
			}
			ok, _ := regexp.Match(p.Match, b)
			if !ok {
				return "red", desc + "，前 256 KiB 正文未匹配"
			}
		}
		return "green", desc
	case "dns_race":
		host := p.Target
		if host == "" {
			host = "www.baidu.com"
		}
		rows, e := speedtest.DNSWithServer(ctx, host, p.DNS)
		if e != nil {
			return fail(e)
		}
		var details []string
		count := 0
		for _, r := range rows {
			if len(r.IPs) > 0 {
				count++
				details = append(details, fmt.Sprintf("%s %.2fms %s", r.Source, r.Ms, strings.Join(r.IPs, ",")))
			} else {
				details = append(details, r.Source+" 无回应")
			}
		}
		level := "green"
		if count == 0 {
			level = "red"
		} else if count < len(rows) {
			level = "yellow"
		}
		return level, strings.Join(details, "；")
	case "ghost_sample":
		targets := strings.FieldsFunc(target, func(r rune) bool { return r == ' ' || r == ',' || r == '，' })
		r, e := ghostloss.Run(ctx, ghostloss.Config{Targets: targets, DurationSec: 3, IntervalMS: 750}, nil)
		if e != nil {
			return fail(e)
		}
		issues := 0
		for _, f := range r.Frames {
			for _, p := range f.Points {
				if !p.OK {
					issues++
				}
			}
		}
		level := "green"
		if issues > 0 || len(r.Frames) == 0 {
			level = "yellow"
		}
		return level, fmt.Sprintf("%d 轮、%d 个目标，%d 次无回应", len(r.Frames), len(targets), issues)
	case "mtr":
		var last mtr.Snapshot
		e := mtr.Run(ctx, mtr.Config{Target: target, MaxHops: 16, Count: 1}, func(s mtr.Snapshot) { last = s })
		if e != nil {
			return fail(e)
		}
		parts := []string{}
		for _, h := range last.Hops {
			parts = append(parts, fmt.Sprintf("%d %s", h.TTL, h.Address))
		}
		level := "yellow"
		if last.Complete && !last.LoopDetected {
			level = "green"
		}
		return level, strings.Join(parts, " → ")
	default:
		return a.branchSpecial(ctx, action, target, index, p)
	}
}
