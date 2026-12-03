// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"errors"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"netpulse/internal/p2pdrop"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) DropStart() error {
	if a.dataDir == "" {
		return errors.New("工作台尚未就绪")
	}
	return a.drop.Start(filepath.Join(a.dataDir, "p2pdrop"), "", "windows", a.GetVersion())
}
func (a *App) DropStop()                                        { a.drop.Stop() }
func (a *App) DropStatus() p2pdrop.View                         { return a.drop.View() }
func (a *App) DropConnect(address string) (p2pdrop.Peer, error) { return a.drop.Connect(address) }
func (a *App) DropText(address, text string) (string, error) {
	return a.drop.Send(address, "", "", text, false)
}
func (a *App) DropFile(address string) (string, error) {
	p, e := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择发送的文件（最多 1 GiB）"})
	if e != nil || p == "" {
		return "", e
	}
	return a.drop.Send(address, filepath.Base(p), p, "", false)
}
func (a *App) DropFiles(address string) error {
	paths, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择要依次快传的文件（最多 10 个）"})
	if err != nil || len(paths) == 0 {
		return err
	}
	files := make([]p2pdrop.QueuedFile, 0, len(paths))
	for _, path := range paths {
		files = append(files, p2pdrop.QueuedFile{Name: filepath.Base(path), Path: path})
	}
	return a.drop.QueueFiles(address, files)
}
func (a *App) DropForget(address string) error         { return a.drop.Forget(address) }
func (a *App) DropDecide(id string, accept bool) error { return a.drop.Decide(id, accept) }
func (a *App) DropCancel(id string)                    { a.drop.Cancel(id) }
func (a *App) DropAuto(enabled bool)                   { a.drop.Auto(enabled) }

// DropOpenInbox opens only the current site's transfer cache in the system file manager.
func (a *App) DropOpenInbox() error {
	if a.dataDir == "" {
		return errors.New("工作台尚未就绪")
	}
	inbox := filepath.Join(a.dataDir, "p2pdrop", "inbox")
	if err := os.MkdirAll(inbox, 0700); err != nil {
		return err
	}
	return openDropFolder(inbox)
}

func (a *App) DropSave(id string) error {
	p, e := a.drop.Received(id)
	if e != nil {
		return e
	}
	dest, e := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "另存收到的文件", DefaultFilename: filepath.Base(p)})
	if dest == "" || e != nil {
		return e
	}
	src, e := os.Open(p)
	if e != nil {
		return e
	}
	defer src.Close()
	tmp, e := os.CreateTemp(filepath.Dir(dest), ".netpulse-drop-")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, e = io.Copy(tmp, src); e != nil {
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return os.Rename(tmp.Name(), dest)
}

// DropReadQR reads only a pairing endpoint from an operator-selected small image.
func (a *App) DropReadQR() (string, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "读取快传接收二维码", Filters: []runtime.FileFilter{{DisplayName: "二维码图片", Pattern: "*.png;*.jpg;*.jpeg"}}})
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (4<<20)+1))
	if err != nil || len(data) > 4<<20 {
		return "", errors.New("请选择不超过 4 MiB 的二维码原图")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 || int64(cfg.Width)*int64(cfg.Height) > 6000000 {
		return "", errors.New("图片尺寸无效，请选择二维码原图")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	bm, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", err
	}
	result, err := qrcode.NewQRCodeReader().Decode(bm, map[gozxing.DecodeHintType]interface{}{gozxing.DecodeHintType_TRY_HARDER: true})
	if err != nil || !strings.HasPrefix(result.GetText(), "npdrop://") || len(result.GetText()) > 90 {
		return "", errors.New("未找到局域网快传接收码")
	}
	return result.GetText(), nil
}
func (a *App) DropNotices() []p2pdrop.Notice { return a.drop.Notices() }
