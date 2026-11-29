package switchcli

import (
	"context"
	"errors"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var templates = map[string][]string{
	"huawei": {"display interface brief", "display transceiver diagnosis interface", "display mac-address", "display arp", "display logbuffer", "display current-configuration", "display poe power"},
	"h3c":    {"display interface brief", "display transceiver diagnosis interface", "display mac-address", "display arp", "display logbuffer", "display current-configuration", "display poe interface power"},
	"ruijie": {"show interfaces status", "show interfaces transceiver diagnosis", "show mac-address-table", "show arp", "show logging", "show running-config", "show poe interfaces"},
	"cisco":  {"show interfaces status", "show interfaces transceiver detail", "show mac address-table", "show ip arp", "show logging", "show running-config", "show power inline"},
}
var keys = []string{"interfaces", "optics", "mac", "arp", "logs", "backup", "poe-status"}
var portName = regexp.MustCompile(`^[A-Za-z][A-Za-z-]{0,32} ?[0-9]{1,3}(/[0-9]{1,3}){0,3}$`)

func Plan(vendor, task, port string) ([]string, error) {
	t, ok := templates[vendor]
	if !ok {
		return nil, errors.New("请选择交换机系统")
	}
	for i, k := range keys {
		if k == task {
			return []string{t[i]}, nil
		}
	}
	if !portName.MatchString(port) {
		return nil, errors.New("请输入完整物理接口名，例如 GigabitEthernet1/0/1")
	}
	if task == "tdr-result" {
		switch vendor {
		case "cisco":
			return []string{"show cable-diagnostics tdr interface " + port}, nil
		case "ruijie":
			return []string{"show interfaces " + port + " line-detect"}, nil
		default:
			return nil, errors.New("此模板在测距命令返回时直接显示结果")
		}
	}
	if task != "tdr" {
		return nil, errors.New("未知巡检项目")
	}
	switch vendor {
	case "huawei", "h3c":
		return []string{"system-view", "interface " + port, "virtual-cable-test"}, nil
	case "ruijie":
		return []string{"configure terminal", "interface " + port, "line-detect"}, nil
	default:
		return []string{"test cable-diagnostics tdr interface " + port}, nil
	}
}

// Only exact catalog reads bypass confirmation; abbreviations and compound commands also prompt.
func NeedsApproval(line string) (bool, error) {
	if len(line) > 512 || strings.TrimSpace(line) == "" || strings.IndexFunc(line, unicode.IsControl) >= 0 {
		return true, errors.New("终端仅接受单行命令，最多 512 字节")
	}
	if line == "show system-info" || line == "display version" || line == "show version" {
		return false, nil
	}
	for _, commands := range templates {
		for _, cmd := range commands {
			if strings.EqualFold(strings.TrimSpace(line), cmd) {
				return false, nil
			}
		}
	}
	return true, nil
}

type Pair struct {
	Pair   string   `json:"pair"`
	State  string   `json:"state"`
	Meters *float64 `json:"meters,omitempty"`
}

var pairPat = regexp.MustCompile(`(?i)\bpair\s*[-:]?\s*([a-d1-4])\b`)
var distance = regexp.MustCompile(`(?i)([0-9]+(?:\.[0-9]+)?)\s*(?:\+/-\s*[0-9.]+\s*)?(?:m\b|met(?:er|re)|米)`)
var lengthField = regexp.MustCompile(`(?i)length(?:\s*\([^)]*\))?\s*:\s*([0-9.]+)`)
var states = regexp.MustCompile(`(?i)\b(open/short|short(?:ed)?|open|ok|normal|broken|unknown|invalid|inprogress)\b`)

var shortPair = regexp.MustCompile(`(?i)^\s*([a-d1-4])\s+(ok|open|short|normal)\s+([0-9.]+)\s*$`)

func ParseTDR(s string) []Pair {
	m := map[string]Pair{}
	for _, line := range strings.Split(s, "\n") {
		if a := shortPair.FindStringSubmatch(line); a != nil {
			line = "Pair " + a[1] + " " + a[2] + " " + a[3] + " m"
		}
		hit := pairPat.FindStringSubmatchIndex(line)
		key := ""
		if hit != nil {
			key = strings.ToUpper(line[hit[2]:hit[3]])
			line = line[hit[1]:]
		} else if strings.HasPrefix(strings.ToLower(strings.TrimSpace(line)), "cable status:") {
			key = "整线"
		} else {
			continue
		}
		p := m[key]
		p.Pair = key
		st := strings.ToLower(states.FindString(line))
		switch st {
		case "open", "broken":
			p.State = "开路"
		case "short", "shorted":
			p.State = "短路"
		case "open/short":
			p.State = "开路或短路"
		case "normal", "ok":
			p.State = "正常"
		case "unknown", "invalid", "inprogress":
			p.State = "结果未出"
		}
		num := lengthField.FindStringSubmatch(line)
		if num == nil {
			num = distance.FindStringSubmatch(line)
		}
		if num != nil {
			n, e := strconv.ParseFloat(num[1], 64)
			if e == nil {
				p.Meters = &n
			}
		}
		if p.State != "" || p.Meters != nil {
			m[key] = p
		}
	}
	out := []Pair{}
	for _, p := range m {
		if p.State == "" {
			p.State = "未报告状态"
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Pair < out[j].Pair })
	return out
}

// Measure runs only the selected vendor's fixed sequence. Starting the test may interrupt the port.
func (s *Session) Measure(ctx context.Context, vendor, port string, approved bool) ([]Pair, error) {
	if !approved {
		return nil, errors.New("启动测距前必须确认业务影响")
	}
	steps, e := Plan(vendor, "tdr", port)
	if e != nil {
		return nil, e
	}
	s.command.Lock()
	defer s.command.Unlock()
	// Mode changes must complete one prompt at a time. Never confirm an intermediate command.
	for _, line := range steps[:len(steps)-1] {
		v, e := s.executeLocked(ctx, []string{line}, true)
		if e != nil {
			return nil, e
		}
		if deviceConfirmation.MatchString(v) {
			return nil, errors.New("设备要求额外确认，已停止，请检查终端回显")
		}
	}
	v, e := s.executeLocked(ctx, steps[len(steps)-1:], true)
	if e != nil {
		return nil, e
	}
	if deviceConfirmation.MatchString(v) {
		v, e = s.executeLocked(ctx, []string{"y"}, true)
		if e != nil {
			return nil, e
		}
	}
	pairs := ParseTDR(v)
	if vendor != "cisco" {
		exit := "return"
		if vendor == "ruijie" {
			exit = "end"
		}
		if _, e = s.executeLocked(ctx, []string{exit}, true); e != nil {
			return pairs, e
		}
	}
	if len(pairs) > 0 {
		return pairs, nil
	}
	read, e := Plan(vendor, "tdr-result", port)
	if e != nil {
		return nil, errors.New("设备没有返回可识别的线对结果，请查看终端原文")
	}
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, errors.New("测距结果尚未就绪，可稍后读取结果")
		case <-ticker.C:
			raw, e := s.executeLocked(ctx, read, true)
			if e != nil {
				return nil, e
			}
			p := ParseTDR(raw)
			if len(p) > 0 && !strings.Contains(strings.ToLower(raw), "inprogress") {
				return p, nil
			}
		}
	}
}
