package switchcli

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var physicalPoEPort = regexp.MustCompile(`(?i)^(?:gi|ge|gigabitethernet|fa|fastethernet|eth|ethernet|te|tengigabitethernet|xgigabitethernet|ten-gigabitethernet) ?[0-9]{1,3}(?:/[0-9]{1,3}){0,3}$`)

type poeCommands struct{ enter, inspect, off, on, exit string }

func poePlan(vendor, port string) (poeCommands, error) {
	if !physicalPoEPort.MatchString(port) {
		return poeCommands{}, errors.New("请填写一个物理网口，如 GigabitEthernet1/0/1")
	}
	switch vendor {
	case "huawei", "h3c":
		return poeCommands{"system-view", "display this", "undo poe enable", "poe enable", "return"}, nil
	case "ruijie":
		return poeCommands{"configure terminal", "show running-config interface " + port, "no poe enable", "poe enable", "end"}, nil
	case "cisco":
		return poeCommands{"configure terminal", "do show running-config interface " + port, "power inline never", "power inline auto", "end"}, nil
	}
	return poeCommands{}, errors.New("本机型没有 PoE 重启模板")
}
func lastPrompt(s string) string {
	clean := strings.TrimSpace(ansi.ReplaceAllString(s, ""))
	return strings.TrimSpace(clean[strings.LastIndex(clean, "\n")+1:])
}

// Accept abbreviations only when the interface family and full slot/port suffix match.
func canonicalPoEPort(port string) string {
	if !physicalPoEPort.MatchString(port) {
		return ""
	}
	v := strings.ToLower(strings.ReplaceAll(port, " ", ""))
	i := strings.IndexAny(v, "0123456789")
	family := v[:i]
	switch family {
	case "gi", "ge":
		family = "gigabitethernet"
	case "fa":
		family = "fastethernet"
	case "eth":
		family = "ethernet"
	case "te", "ten-gigabitethernet":
		family = "tengigabitethernet"
	}
	return family + v[i:]
}
func plainPoEMode(vendor, port, s string) bool {
	iface, enabled := false, false
	for _, line := range strings.Split(strings.ToLower(s), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "interface ") {
			if iface || canonicalPoEPort(strings.TrimPrefix(line, "interface ")) != canonicalPoEPort(port) {
				return false
			}
			iface = true
		}
		if line == "poe enable" {
			enabled = true
		}
		if line == "undo poe enable" || line == "no poe enable" || strings.HasPrefix(line, "power inline ") && line != "power inline auto" {
			return false
		}
	}
	return iface && (vendor != "h3c" || enabled)
}
func (s *Session) CyclePoE(ctx context.Context, vendor, port string, approved bool) (string, error) {
	return s.cyclePoE(ctx, vendor, port, approved, 3*time.Second)
}
func (s *Session) cyclePoE(ctx context.Context, vendor, port string, approved bool, hold time.Duration) (string, error) {
	if !approved {
		return "", errors.New("PoE 重启会断开摄像头供电，请先确认设备和端口")
	}
	cmd, err := poePlan(vendor, port)
	if err != nil {
		return "", err
	}
	s.command.Lock()
	defer s.command.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	prompt := lastPrompt(s.View(0).Text)
	vrp := vendor == "huawei" || vendor == "h3c"
	if !cliPrompt.MatchString(prompt) || bootPrompt.MatchString(prompt) || strings.Contains(prompt, "(") || vrp != strings.HasPrefix(prompt, "<") || (!vrp && !strings.HasSuffix(prompt, "#")) {
		return "", errors.New("请先回到交换机运行态提示符")
	}
	// Use a separate hard deadline during power restoration, even if the page is closed.
	life, stop := context.WithTimeout(context.Background(), 32*time.Second)
	defer stop()
	halt := context.AfterFunc(life, s.Close)
	defer halt()
	issue := func(parent context.Context, line string) (string, error) {
		if err := parent.Err(); err != nil {
			return "", err
		}
		c, cancel := context.WithTimeout(parent, 4*time.Second)
		defer cancel()
		start := s.View(1 << 62).Cursor
		if err := s.send(line, approved); err != nil {
			return "", err
		}
		out, err := s.wait(c, start)
		if deviceConfirmation.MatchString(strings.TrimSpace(out)) {
			return "", errors.New("设备另有交互提示，请在终端核对")
		}
		return out, err
	}
	if _, err = issue(ctx, cmd.enter); err != nil {
		return "", err
	}
	defer func() { _, _ = issue(life, cmd.exit) }()
	out, err := issue(ctx, "interface "+port)
	if err != nil {
		return "", err
	}
	p := lastPrompt(out)
	if vrp && (!strings.HasPrefix(p, "[") || !strings.Contains(p, "-") || strings.HasPrefix(p, "[~") || strings.HasPrefix(p, "[*")) || !vrp && !strings.Contains(strings.ToLower(p), "(config-if") {
		return "", errors.New("设备未进入可立即生效的单端口配置视图")
	}
	config, err := issue(ctx, cmd.inspect)
	if err != nil {
		return "", err
	}
	if !plainPoEMode(vendor, port, config) {
		return "", errors.New("端口原供电设置无法安全还原，请在终端核对当前配置")
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	_, offErr := issue(life, cmd.off)
	if offErr == nil {
		timer := time.NewTimer(hold)
		select {
		case <-timer.C:
		case <-ctx.Done():
		}
		timer.Stop()
	}
	if _, err = issue(life, cmd.on); err != nil {
		return "", fmt.Errorf("%s 端口的复电命令未获确认，请在现场核对供电：%w", port, err)
	}
	if offErr != nil {
		return "", fmt.Errorf("断电命令未获确认，已重新下发复电：%w", offErr)
	}
	if ctx.Err() != nil {
		return "", fmt.Errorf("巡检已取消，已重新下发复电：%w", ctx.Err())
	}
	return port + " 已下发断电和复电命令，请查看 PoE 状态并等待摄像头重新上线。", nil
}
