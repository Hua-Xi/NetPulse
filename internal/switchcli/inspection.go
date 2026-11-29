package switchcli

import (
	"context"
	"errors"
	"strings"
)

// InspectReadOnly uses the authenticated terminal selected by the operator and accepts
// catalog entries only. Do not type into a boot menu, login dialog or configuration prompt.
func (s *Session) InspectReadOnly(ctx context.Context, vendor, task string) (string, error) {
	switch task {
	case "interfaces", "optics", "mac", "arp", "logs":
	default:
		return "", errors.New("请选择只读巡检项目")
	}
	lines, err := Plan(vendor, task, "")
	if err != nil {
		return "", err
	}
	s.command.Lock()
	defer s.command.Unlock()
	v := s.View(0)
	clean := strings.TrimSpace(ansi.ReplaceAllString(v.Text, ""))
	last := strings.TrimSpace(clean[strings.LastIndex(clean, "\n")+1:])
	if v.Closed || !cliPrompt.MatchString(last) || bootPrompt.MatchString(last) || strings.Contains(last, "(") {
		return "", errors.New("请先正常登录，退回交换机的运行态提示符")
	}
	return s.executeLocked(ctx, lines, false)
}
