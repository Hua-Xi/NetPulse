// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"errors"
	"io"
	"os"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/projectio"
	"netpulse/internal/rectify"
)

const issueExt = "*.netpulse-issues.json"

func (a *App) PickRectificationFile() (string, error) {
	path, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "选择网脉整改单", Filters: []runtime.FileFilter{{DisplayName: "网脉整改单", Pattern: issueExt}, {DisplayName: "JSON 文件", Pattern: "*.json"}},
	})
	if e != nil || path == "" {
		return "", e
	}
	f, e := os.Open(path)
	if e != nil {
		return "", errors.New("无法打开该文件，请检查读取权限")
	}
	defer f.Close()
	b, e := io.ReadAll(io.LimitReader(f, rectify.MaxFile+1))
	if e != nil || len(b) > rectify.MaxFile || !utf8.Valid(b) {
		return "", errors.New("请选择不超过 3 MiB 的 UTF-8 整改单")
	}
	if _, e = rectify.ParseFile(string(b)); e != nil {
		return "", e
	}
	return string(b), nil
}
func (a *App) PreviewRectifications(revision, raw string) (rectify.Preview, error) {
	if _, err := a.projectName(); err != nil {
		return rectify.Preview{}, err
	}
	board, e := a.store.Rectifications(a.ctx)
	if e != nil {
		return rectify.Preview{}, e
	}
	return board.Preview(revision, raw)
}
func (a *App) ExportRectificationFile(revision string) (string, error) {
	name, e := a.projectName()
	if e != nil {
		return "", e
	}
	board, e := a.store.Rectifications(a.ctx)
	if e != nil {
		return "", e
	}
	raw, e := board.Export(name, revision)
	if e != nil {
		return "", e
	}
	if e = projectio.CheckVault(a.ctx, a.store, []byte(raw)); e != nil {
		return "", e
	}
	if a.store != a.catalog {
		if e = projectio.CheckVault(a.ctx, a.catalog, []byte(raw)); e != nil {
			return "", e
		}
	}
	path, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title: "保存网脉整改单", DefaultFilename: "现场整改.netpulse-issues.json",
		Filters: []runtime.FileFilter{{DisplayName: "网脉整改单", Pattern: issueExt}},
	})
	if e != nil || path == "" {
		return "", e
	}
	return path, projectio.Write(path, []byte(raw))
}
