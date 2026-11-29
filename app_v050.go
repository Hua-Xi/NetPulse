package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"netpulse/internal/switchcli"
)

func (a *App) SwitchIdentify() (switchcli.Identity, error) {
	s, err := a.currentSwitch()
	if err != nil {
		return switchcli.Identity{}, err
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "switch-command")
	if err != nil {
		return switchcli.Identity{}, err
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	return s.Identify(ctx)
}

func (a *App) SwitchManual(vendor, keyword string) []switchcli.ManualEntry {
	return switchcli.SearchManual(vendor, keyword)
}

func manualRoots() ([]string, error) {
	path, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return []string{filepath.Dir(path), userDataDir()}, nil
}

func (a *App) SwitchManualFiles(model string) ([]switchcli.ManualFile, error) {
	roots, err := manualRoots()
	if err != nil {
		return nil, err
	}
	return switchcli.LocalManuals(roots, model)
}

func (a *App) OpenSwitchManual(root int, name string) error {
	roots, err := manualRoots()
	if err != nil {
		return err
	}
	return switchcli.OpenManual(roots, root, name)
}

func (a *App) SwitchRecoveryGuide(vendor string) (switchcli.RescueGuide, error) {
	return switchcli.Rescue(vendor)
}

func (a *App) SaveCameraMosaic(encoded string) (string, error) {
	if encoded == "" {
		return "", errors.New("请先抓取一页监控画面")
	}
	path, err := a.savePNG(encoded, "监控画面验收拼图", 3200, 11000)
	if err != nil || path == "" {
		return path, err
	}
	if a.store == nil {
		return path, errors.New("图片已保存，未打开现场数据库")
	}
	return path, a.store.PutDocument(a.ctx, "handover-images", "mosaic", "data:image/png;base64,"+encoded)
}
