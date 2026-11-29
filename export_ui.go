package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"image/png"
	"os"
)

func (a *App) SaveInspectionPNG(encoded string) (string, error) {
	if len(encoded) > 48<<20 {
		return "", errors.New("导出图片过大")
	}
	b, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return "", e
	}
	cfg, e := png.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width > 3200 || cfg.Height > 3200 {
		return "", errors.New("无效的巡检平面图")
	}
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "导出巡检平面图", DefaultFilename: "NetPulse-巡检平面图.png", Filters: []runtime.FileFilter{{DisplayName: "PNG 图片", Pattern: "*.png"}}})
	if path == "" || e != nil {
		return "", e
	}
	return path, os.WriteFile(path, b, 0600)
}
