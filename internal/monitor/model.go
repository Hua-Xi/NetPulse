package monitor

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"

	"netpulse/internal/ping"
)

const MaxTargets = 24

type Target struct {
	IP       string `json:"ip"`
	Name     string `json:"name"`
	Group    string `json:"group"`
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	Role     string `json:"role"`
}
type Workspace struct {
	Name       string   `json:"name"`
	Targets    []Target `json:"targets"`
	Payload    int      `json:"payload"`
	Burst      int      `json:"burst"`
	Camera     bool     `json:"camera"`
	Privacy    bool     `json:"privacy"`
	Evidence   bool     `json:"evidence"`
	Toast      bool     `json:"toast"`
	Sound      bool     `json:"sound"`
	SpikeMS    int      `json:"spikeMs"`
	LossRounds int      `json:"lossRounds"`
}

func (w Workspace) Normalize() (Workspace, error) {
	w.Name = strings.TrimSpace(w.Name)
	if w.Name == "" || len(w.Name) > 128 {
		return w, errors.New("请输入工作区名称（最多128字节）")
	}
	if len(w.Targets) == 0 || len(w.Targets) > MaxTargets {
		return w, fmt.Errorf("每个工作区须有 1–%d 个目标", MaxTargets)
	}
	if w.Payload == 0 {
		w.Payload = 1400
	}
	if w.Burst == 0 {
		w.Burst = 1
	}
	if w.SpikeMS == 0 {
		w.SpikeMS = 100
	}
	if w.LossRounds == 0 {
		w.LossRounds = 3
	}
	if w.Burst < 1 || w.Burst > 8 || w.Payload < 1 || w.Payload > 1400 || w.SpikeMS < 1 || w.SpikeMS > 5000 || w.LossRounds < 1 || w.LossRounds > 30 {
		return w, errors.New("参数超限：载荷 1–1400B、突发 1–8 包、尖峰 1–5000ms、连续丢包 1–30 轮")
	}
	w.Targets = append([]Target(nil), w.Targets...)
	seen := map[string]bool{}
	for i, t := range w.Targets {
		t.IP = strings.TrimSpace(t.IP)
		t.Name = strings.TrimSpace(t.Name)
		t.Group = strings.TrimSpace(t.Group)
		t.Protocol = strings.ToLower(strings.TrimSpace(t.Protocol))
		a := net.ParseIP(t.IP)
		if a == nil && t.Protocol == "https" {
			// Accept hostnames in HTTPS workspaces; port is a separate field.
			if len(t.IP) > 253 || strings.ContainsAny(t.IP, "/@?#:%[]") || !validHTTPSHost(t.IP) {
				return w, fmt.Errorf("第 %d 个 HTTPS 主机名无效", i+1)
			}
			t.IP = strings.ToLower(t.IP)
		} else {
			if a == nil || a.IsMulticast() || a.IsUnspecified() || t.IP == "255.255.255.255" {
				return w, fmt.Errorf("第 %d 个目标需为单播 IPv4 / IPv6 地址", i+1)
			}
			t.IP = a.String()
		}
		if len(t.Name) > 128 || len(t.Group) > 128 {
			return w, errors.New("目标名和分组最多128字节")
		}
		if t.Name == "" {
			t.Name = t.IP
		}
		if t.Group == "" {
			t.Group = "未分组"
		}
		if t.Protocol == "" || t.Protocol == "ping" {
			t.Protocol = "icmp"
		}
		if t.Role == "" && (strings.Contains(t.Group, "汇聚") || strings.Contains(t.Group, "核心")) {
			t.Role = "core"
		}
		switch t.Protocol {
		case "icmp":
			t.Port = 0
		case "tcp":
			if t.Port == 0 {
				t.Port = 80
			}
		case "https":
			if t.Port == 0 {
				t.Port = 443
			}
		case "dns":
			if t.Port == 0 {
				t.Port = 53
			}
		default:
			return w, fmt.Errorf("第 %d 个目标仅支持 ICMP / TCP / DNS / HTTPS", i+1)
		}
		if t.Port < 0 || t.Port > 65535 {
			return w, fmt.Errorf("第 %d 个目标端口超出范围", i+1)
		}
		key := fmt.Sprintf("%s/%s/%d", t.IP, t.Protocol, t.Port)
		if seen[key] {
			return w, fmt.Errorf("第 %d 个目标重复", i+1)
		}
		seen[key] = true
		w.Targets[i] = t
	}
	return w, nil
}
func Parse(text string) ([]Target, error) {
	if len(text) > 96*1024 {
		return nil, errors.New("导入文本过长")
	}
	text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff"))
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	first, _, _ := strings.Cut(text, "\n")
	if strings.Contains(first, "\t") {
		r.Comma = '\t'
	}
	targets := []Target{}
	for row := 1; ; row++ {
		f, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("第 %d 行格式错误：%w", row, err)
		}
		if row == 1 && strings.EqualFold(strings.TrimSpace(f[0]), "IP") {
			continue
		}
		if len(f) != 5 {
			return nil, fmt.Errorf("第 %d 行须有 IP、名称、分组、协议、端口五列", row)
		}
		port := 0
		if strings.TrimSpace(f[4]) != "" {
			port, err = strconv.Atoi(strings.TrimSpace(f[4]))
			if err != nil || port < 1 || port > 65535 {
				return nil, fmt.Errorf("第 %d 行端口无效", row)
			}
		}
		targets = append(targets, Target{IP: f[0], Name: f[1], Group: f[2], Protocol: f[3], Port: port})
		if len(targets) > MaxTargets {
			return nil, errors.New("最多导入 24 个目标")
		}
	}
	w, err := (Workspace{Name: "导入", Targets: targets}).Normalize()
	return w.Targets, err
}

type Metrics struct {
	Sent     int     `json:"sent"`
	Received int     `json:"received"`
	Loss     float64 `json:"loss"`
	Jitter   float64 `json:"jitter"`
	P95      float64 `json:"p95"`
	Median   float64 `json:"median"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	MOS      float64 `json:"mos"`
	Grade    string  `json:"grade"`
}

func round(x float64) float64 { return math.Round(x*100) / 100 }

// MOS is an E-model-inspired estimate based on RTT/2, jitter and loss.
func MOS(rtt, jitter, loss float64) (float64, string) {
	delay := rtt/2 + 2*jitter + 10
	impairment := 0.024*delay + 0.11*math.Max(delay-177.3, 0)
	r := math.Max(0, math.Min(100, 93.2-impairment-30*math.Log1p(0.15*loss)))
	m := round(math.Max(1, math.Min(5, 1+0.035*r+0.000007*r*(r-60)*(100-r))))
	switch {
	case m >= 4:
		return m, "高清会议"
	case m >= 3:
		return m, "轻微卡顿"
	default:
		return m, "严重影响业务"
	}
}
func Measure(values []float64) Metrics {
	var m Metrics
	v := make([]float64, 0, len(values))
	sum, jit := 0., 0.
	for _, x := range values {
		m.Sent++
		if x < 0 {
			continue
		}
		if len(v) > 0 {
			jit += math.Abs(x - v[len(v)-1])
		}
		v = append(v, x)
		sum += x
	}
	m.Received = len(v)
	if m.Sent == 0 {
		return m
	}
	m.Loss = round(100 * float64(m.Sent-m.Received) / float64(m.Sent))
	if len(v) == 0 {
		m.MOS, m.Grade = 1, "严重影响业务"
		return m
	}
	if len(v) > 1 {
		m.Jitter = round(jit / float64(len(v)-1))
	}
	sort.Float64s(v)
	m.Min, m.Max = v[0], v[len(v)-1]
	m.Median = round((v[len(v)/2] + v[(len(v)-1)/2]) / 2)
	m.P95 = round(v[int(math.Ceil(.95*float64(len(v))))-1])
	m.MOS, m.Grade = MOS(sum/float64(len(v)), m.Jitter, m.Loss)
	return m
}

func value(p ping.Sample) float64 {
	if p.Status == "success" {
		return p.RTTMs
	}
	return -1
}

func validHTTPSHost(s string) bool {
	for _, part := range strings.Split(s, ".") {
		if len(part) == 0 || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}
