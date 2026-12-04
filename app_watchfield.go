// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"errors"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io"
	"netpulse/internal/watchdiag"
	"os"
)

func (a *App) SentinelStart(adapter int, source string, q watchdiag.SentinelConfig) error {
	w, e := watchDiagWork(watchdiag.Input{Adapter: adapter, Source: source})
	if e != nil {
		return e
	}
	return a.overnight.Start(a.dataDir, a.CurrentProject(), source, q, w.Echo)
}
func (a *App) SentinelStop() { a.overnight.Stop(false) }
func (a *App) SentinelView(source string) (watchdiag.SentinelView, error) {
	return a.overnight.View(a.dataDir, a.CurrentProject(), source)
}
func (a *App) WatchPlatformImport(source string) (watchdiag.PlatformAudit, error) {
	p, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择平台设备清单", Filters: []runtime.FileFilter{{DisplayName: "平台 CSV / XLSX", Pattern: "*.csv;*.xlsx"}}})
	if e != nil || p == "" {
		return watchdiag.PlatformAudit{}, e
	}
	f, e := os.Open(p)
	if e != nil {
		return watchdiag.PlatformAudit{}, e
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, watchdiag.MaxPlatformBytes+1))
	if e != nil {
		return watchdiag.PlatformAudit{}, e
	}
	return a.watchDiag.Platform(a.CurrentProject(), source, b)
}
func (a *App) WatchHTML(source string, masked bool) (string, error) {
	if !watchdiag.PrivateIP(source) {
		return "", errors.New("请选择现场网口")
	}
	v, e := a.SentinelView(source)
	if e != nil {
		return "", e
	}
	html, e := a.watchDiag.HTML(a.CurrentProject(), source, masked, v, a.lanBench.Activity().Client)
	if e != nil {
		return "", e
	}
	p, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存离线 HTML 体检报告", DefaultFilename: "NetPulse-现场网络与监控体检报告.html", Filters: []runtime.FileFilter{{DisplayName: "HTML 报告", Pattern: "*.html"}}})
	if e != nil || p == "" {
		return p, e
	}
	return p, os.WriteFile(p, []byte(html), 0600)
}
