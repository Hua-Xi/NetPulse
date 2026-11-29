package health

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"sync"
	"time"

	"netpulse/internal/envcheck"
	"netpulse/internal/ping"
	"netpulse/internal/toolbox"
)

type HealthStep struct {
	Title  string `json:"title"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}
type HealthProgress struct {
	Running    bool         `json:"running"`
	Steps      []HealthStep `json:"steps"`
	Conclusion string       `json:"conclusion"`
	WiFiAdvice string       `json:"wifiAdvice,omitempty"`
	LinkIndex  int          `json:"linkIndex,omitempty"`
	SSID       string       `json:"ssid,omitempty"`
}
type Check struct {
	mu         sync.Mutex
	state      HealthProgress
	cancel     context.CancelFunc
	done       chan struct{}
	closed     bool
	nativeBusy [3]bool
	native     sync.WaitGroup
}

func (q *Check) Start(ctx context.Context) error { return q.start(ctx, liveHealth(), 5*time.Second) }
func (q *Check) Stop() {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cancel != nil {
		q.cancel()
	}
}
func Run(ctx context.Context) (HealthProgress, error) {
	var q Check
	if e := q.Start(ctx); e != nil {
		return HealthProgress{}, e
	}
	<-q.done
	q.Close()
	return q.View(), ctx.Err()
}
func (q *Check) Close() {
	q.mu.Lock()
	q.closed = true
	if q.cancel != nil {
		q.cancel()
	}
	d := q.done
	q.mu.Unlock()
	if d != nil {
		<-d
	}
	q.native.Wait()
}
func (q *Check) View() HealthProgress {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := q.state
	s.Steps = append([]HealthStep{}, s.Steps...)
	return s
}

type healthInputs struct {
	link  func() (envcheck.Link, error)
	proxy func() (envcheck.ProxyState, error)
	hosts func() ([]toolbox.Mapping, error)
	probe func(context.Context, ping.Config, int) ping.Sample
}

func liveHealth() healthInputs {
	return healthInputs{envcheck.ActiveLink, envcheck.ReadProxy, toolbox.LocalHosts, ping.Probe}
}
func (q *Check) start(parent context.Context, in healthInputs, budget time.Duration) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return errors.New("应用正在退出")
	}
	if q.cancel != nil {
		return errors.New("体检正在进行")
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	done := make(chan struct{})
	q.done = done
	q.cancel = cancel
	titles := []string{"本机链路 / Wi-Fi", "默认网关", "系统代理与 Hosts", "本地与阿里 DNS", "百度 HTTPS"}
	q.state = HealthProgress{Running: true}
	for _, title := range titles {
		q.state.Steps = append(q.state.Steps, HealthStep{Title: title, Status: "pending"})
	}
	go q.run(ctx, cancel, done, in)
	return nil
}

type checkResult struct{ status, detail string }

func ok(s string) checkResult     { return checkResult{"ok", s} }
func warn(s string) checkResult   { return checkResult{"warn", s} }
func failed(s string) checkResult { return checkResult{"fail", s} }
func (q *Check) run(ctx context.Context, cancel context.CancelFunc, done chan struct{}, in healthInputs) {
	var link envcheck.Link
	steps := []func(context.Context) checkResult{
		func(c context.Context) checkResult {
			var err error
			link, err = localRead(c, q, 0, in.link)
			if err != nil {
				return failed(err.Error())
			}
			s := link.Name
			if link.Speed > 0 {
				s += fmt.Sprintf(" · %.0f Mbps", link.Speed)
			}
			if w := link.WiFi; w != nil {
				q.mu.Lock()
				q.state.SSID = w.SSID
				q.state.LinkIndex = link.Index
				q.mu.Unlock()
				s += fmt.Sprintf(" · %s %s · 信号 %d%%", w.SSID, w.Band, w.Signal)
				if h := w.Advice(0); h != "" {
					return warn(s + "。" + h)
				}
			} else if link.Note != "" {
				return warn(s + "。" + link.Note)
			}
			return ok(s)
		},
		func(c context.Context) checkResult {
			if link.Gateway == "" {
				return warn("未找到默认网关，无法测试本地第一跳")
			}
			var values []float64
			for i := 0; i < 3 && c.Err() == nil; i++ {
				s := in.probe(c, ping.Config{Target: link.Gateway, Address: link.Gateway, Protocol: "icmp", TimeoutMS: 220}, i+1)
				if s.Status == "success" {
					values = append(values, s.RTTMs)
				}
			}
			if len(values) == 0 {
				return failed("网关未回包。请核对网线或无线连接；部分网关会禁 Ping。")
			}
			jitter := 0.
			for i := 1; i < len(values); i++ {
				jitter += math.Abs(values[i] - values[i-1])
			}
			if len(values) > 1 {
				jitter /= float64(len(values) - 1)
			}
			detail := fmt.Sprintf("%s 回应 %d/3，抖动 %.2f ms", link.Gateway, len(values), jitter)
			if link.WiFi != nil {
				if h := link.WiFi.Advice(jitter); h != "" {
					q.mu.Lock()
					q.state.WiFiAdvice = h
					q.state.LinkIndex = link.Index
					q.state.SSID = link.WiFi.SSID
					q.mu.Unlock()
					return warn(detail + "。" + h)
				}
			}
			if len(values) < 3 {
				return warn(detail + "。有漏包，建议延长探测复核。")
			}
			return ok(detail)
		},
		func(c context.Context) checkResult {
			p, e := localRead(c, q, 1, in.proxy)
			m, he := localRead(c, q, 2, in.hosts)
			info := p.Summary()
			if e != nil {
				info = "无法读取系统代理设置"
			}
			if he != nil {
				return warn(info + "；Hosts 读取失败")
			}
			unusual, local := 0, 0
			for _, r := range m {
				if ip := net.ParseIP(r.IP); ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
					local++
				}
				if r.Note == "本机回环" {
					continue
				}
				host := strings.TrimSuffix(strings.ToLower(r.Name), ".")
				publicOverride := host == "baidu.com" || strings.HasSuffix(host, ".baidu.com") || host == "dns.alidns.com" || host == "doh.pub"
				if r.Note != "自定义映射" || publicOverride {
					unusual++
				}
			}
			info += fmt.Sprintf("；Hosts 共 %d 条规则（其中 %d 条指向本机/屏蔽）", len(m), local)
			if unusual > 0 {
				info += fmt.Sprintf("，建议核对 %d 条映射", unusual)
			}
			if p.Manual || p.PAC || e != nil || unusual > 0 {
				return warn(info + "。若网页打不开，请核对这些设置。")
			}
			return ok(info)
		},
		func(c context.Context) checkResult {
			local := ""
			for _, server := range link.DNS {
				if net.ParseIP(server) != nil {
					local = server
					break
				}
			}
			issues := false
			notes := []string{}
			cache := map[string]ping.Sample{}
			for _, item := range [][2]string{{"本地 DNS", local}, {"阿里 DNS", "223.5.5.5"}} {
				server := item[1]
				if server == "" {
					issues = true
					notes = append(notes, "出口未配置 DNS")
					continue
				}
				s, exists := cache[server]
				if !exists {
					s = in.probe(c, ping.Config{Target: server, Address: server, Protocol: "dns", Port: 53, DNSName: "www.baidu.com", DNSType: "A", TimeoutMS: 525}, 1)
					cache[server] = s
				}
				if s.Status != "success" || len(s.Answers) == 0 {
					issues = true
					notes = append(notes, item[0]+" 未得到 A 记录")
				} else {
					notes = append(notes, fmt.Sprintf("%s %.1f ms", item[0], s.RTTMs))
				}
			}
			if issues {
				return warn(strings.Join(notes, "；") + "。检查 DNS 或出站 UDP 53。")
			}
			return ok(strings.Join(notes, "；"))
		},
		func(c context.Context) checkResult {
			s := in.probe(c, ping.Config{Target: "https://www.baidu.com/", Protocol: "http", TimeoutMS: 1550}, 1)
			if s.Status != "success" {
				return failed("百度 HTTPS 未连通，请结合 DNS 与代理项排查。")
			}
			if s.HTTPStatus < 200 || s.HTTPStatus >= 400 {
				return warn(fmt.Sprintf("百度返回 HTTP %d，请核对页面或拦截策略。", s.HTTPStatus))
			}
			return ok(fmt.Sprintf("百度 HTTPS 可达，HTTP %d，%.1f ms", s.HTTPStatus, s.RTTMs))
		},
	}
	budgets := []time.Duration{850 * time.Millisecond, 750 * time.Millisecond, 400 * time.Millisecond, 1150 * time.Millisecond, 1600 * time.Millisecond}
	for i, fn := range steps {
		if ctx.Err() != nil {
			break
		}
		q.mu.Lock()
		q.state.Steps[i].Status = "running"
		q.mu.Unlock()
		sc, stop := context.WithTimeout(ctx, budgets[i])
		v := fn(sc)
		if sc.Err() != nil {
			v = warn("该项未在限时内完成，可在对应工具内复测")
		}
		stop()
		q.mu.Lock()
		q.state.Steps[i].Status = v.status
		q.state.Steps[i].Detail = v.detail
		q.mu.Unlock()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	defer close(done)
	defer cancel()
	summary := "五项检查通过，当前出口可以访问百度 HTTPS。"
	for i := range q.state.Steps {
		s := &q.state.Steps[i]
		if s.Status == "pending" {
			s.Status = "skipped"
			s.Detail = "未执行"
		}
	}
	for _, severity := range []string{"warn", "fail"} {
		for _, s := range q.state.Steps {
			if s.Status == severity {
				summary = "先检查「" + s.Title + "」，再单独复测这一项。"
				break
			}
		}
	}
	if ctx.Err() == context.Canceled {
		summary = "体检已停止。"
	} else if ctx.Err() == context.DeadlineExceeded {
		summary = "已到 5 秒时限，请查看已完成的项目并单独复测超时项。"
	}
	q.state.Conclusion = summary
	q.state.Running = false
	q.cancel = nil
}

// WLAN and WinINet expose synchronous local reads. Enforce the UI's deadline
// without launching repeated reads against a driver which has not returned.
func localRead[T any](ctx context.Context, q *Check, slot int, read func() (T, error)) (T, error) {
	var zero T
	if e := ctx.Err(); e != nil {
		return zero, e
	}
	q.mu.Lock()
	if q.closed || q.nativeBusy[slot] {
		q.mu.Unlock()
		return zero, errors.New("本机驱动仍在响应上一项请求")
	}
	q.nativeBusy[slot] = true
	q.native.Add(1)
	q.mu.Unlock()
	type result struct {
		v T
		e error
	}
	done := make(chan result, 1)
	go func() {
		defer q.native.Done()
		v, e := read()
		q.mu.Lock()
		q.nativeBusy[slot] = false
		q.mu.Unlock()
		done <- result{v, e}
	}()
	select {
	case r := <-done:
		return r.v, r.e
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}
