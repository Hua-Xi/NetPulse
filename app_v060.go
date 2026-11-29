package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/autoheal"
	"netpulse/internal/fiber"
)

type HealView struct {
	At     string            `json:"at"`
	Source string            `json:"source"`
	Action string            `json:"action"`
	Report *autoheal.Report  `json:"report,omitempty"`
	Result *autoheal.Outcome `json:"result,omitempty"`
}
type healCache struct {
	sync.Mutex
	view HealView
}

func (a *App) HealLatest() HealView {
	a.healView.Lock()
	defer a.healView.Unlock()
	return a.healView.view
}
func (a *App) checkHeal(ctx context.Context, index int, source string) (autoheal.Report, error) {
	ctx, end, err := a.fieldJobs.begin(ctx, "heal-check")
	if err != nil {
		return autoheal.Report{}, err
	}
	defer end()
	r, err := a.heal.Check(ctx, index)
	if err == nil {
		a.healView.Lock()
		a.healView.view.Report = &r
		a.healView.view.Source = source
		a.healView.view.At = time.Now().Format(time.RFC3339)
		a.healView.Unlock()
	}
	return r, err
}
func (a *App) HealCheck(index int) (autoheal.Report, error) {
	return a.checkHeal(a.ctx, index, "本机检查")
}
func matchHeal(r autoheal.Report, index int, id, tool string) (autoheal.Plan, error) {
	if index > 0 && r.Evidence.Index == index {
		for _, p := range r.Plans {
			if p.ID == id && (tool == "" || p.Tool == tool) {
				return p, nil
			}
		}
	}
	return autoheal.Plan{}, errors.New("网卡或现场情况已变化，请重新检查后再选方案")
}
func (a *App) DescribeHeal(index int, id, tool string) (autoheal.Plan, error) {
	r := a.HealLatest().Report
	if r == nil {
		return autoheal.Plan{}, errors.New("请先在首页运行离线检查")
	}
	return matchHeal(*r, index, id, tool)
}
func (a *App) executeHeal(ctx context.Context, index int, id, tool string, confirmed bool) (autoheal.Outcome, error) {
	if !confirmed {
		return autoheal.Outcome{}, errors.New("请先核对并允许本次修复")
	}
	p, err := a.DescribeHeal(index, id, tool)
	if err != nil {
		return autoheal.Outcome{}, err
	}
	ctx, end, err := a.fieldJobs.begin(ctx, "heal-apply")
	if err != nil {
		return autoheal.Outcome{}, err
	}
	defer end()
	r, err := a.heal.Apply(ctx, index, id, true)
	if err == nil || r.BackupID != "" {
		a.healView.Lock()
		a.healView.view.Action = p.Tool
		a.healView.view.Result = &r
		a.healView.view.Report = &r.After
		a.healView.view.Source = "修复后复测"
		a.healView.view.At = time.Now().Format(time.RFC3339)
		a.healView.Unlock()
	}
	return r, a.auditAction(ctx, "heal", err)
}
func (a *App) HealApply(index int, id string, confirmed bool) (autoheal.Outcome, error) {
	return a.executeHeal(a.ctx, index, id, "", confirmed)
}
func (a *App) HealUndoProxy(backup string, confirmed bool) error {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "heal-apply")
	if err != nil {
		return err
	}
	defer end()
	if err := a.heal.UndoProxy(ctx, backup, confirmed); err != nil {
		if confirmed {
			return a.auditAction(ctx, "heal", err)
		}
		return err
	}
	a.healView.Lock()
	a.healView.view.Action = ""
	a.healView.Unlock()
	return a.auditAction(ctx, "heal", nil)
}
func (a *App) FiberSpecs() []fiber.Spec { return fiber.Specs() }
func (a *App) FiberCalculate(input fiber.PowerInput) (fiber.PowerResult, error) {
	return fiber.Calculate(input)
}
func (a *App) FiberOpenTrace() (*fiber.Trace, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "打开 OTDR 测试记录", Filters: []runtime.FileFilter{{DisplayName: "OTDR 曲线", Pattern: "*.sor"}}})
	if err != nil || path == "" {
		return nil, err
	}
	if !strings.EqualFold(filepath.Ext(path), ".sor") {
		return nil, errors.New("请选择 .sor 文件")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	meta, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !meta.Mode().IsRegular() || meta.Size() > 16<<20 {
		return nil, errors.New("请选择不超过 16 MiB 的普通 SOR 文件")
	}
	t, err := fiber.ParseSOR(f)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (a *App) switchInspection(ctx context.Context, vendor, task string) (any, error) {
	s, err := a.currentSwitch()
	if err != nil {
		return nil, err
	}
	ctx, end, err := a.fieldJobs.begin(ctx, "switch-command")
	if err != nil {
		return nil, err
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	out, err := s.InspectReadOnly(ctx, vendor, task)
	if err != nil {
		return nil, err
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	v := map[string]any{"device": a.switchPeer(s), "task": task, "lineCount": len(rows)}
	if task == "logs" {
		var warnings, critical int
		for _, s := range rows {
			l := strings.ToLower(s)
			if strings.Contains(l, "warn") {
				warnings++
			}
			if strings.Contains(l, "error") || strings.Contains(l, "crit") {
				critical++
			}
		}
		v["summary"] = fmt.Sprintf("回显中有 %d 行含警告词、%d 行含错误词。原始日志可在终端查看。", warnings, critical)
	} else {
		var safe []string
		for _, line := range rows {
			lower := strings.ToLower(line)
			if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "community") || strings.Contains(lower, "token") {
				continue
			}
			runes := []rune(line)
			safe = append(safe, string(firstN(runes, 180)))
			if len(safe) >= 48 {
				break
			}
		}
		v["rows"] = safe
	}
	return v, nil
}
