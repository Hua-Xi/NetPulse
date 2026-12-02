package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"netpulse/internal/cctvprov"
)

type VendorRecoveryMaterial struct {
	Name    string `json:"name"`
	MIME    string `json:"mime"`
	Digest  string `json:"digest"`
	Payload string `json:"payload"`
}

func recoveryFilter(vendor, kind string) (runtime.FileFilter, error) {
	if vendor == "dahua" && kind == "xml" {
		return runtime.FileFilter{DisplayName: "ConfigTool XML", Pattern: "*.xml"}, nil
	}
	if kind == "qr" {
		switch vendor {
		case "dahua", "uniview", "vigi", "xm":
			return runtime.FileFilter{DisplayName: "原厂二维码图像", Pattern: "*.png;*.jpg;*.jpeg"}, nil
		}
	}
	return runtime.FileFilter{}, errors.New("所选产品线未提供该材料工作流")
}

const vendorImageLimit = 4 << 20

func checkRecoveryMaterial(vendor, kind, name string, raw []byte) (VendorRecoveryMaterial, error) {
	var data VendorRecoveryMaterial
	if _, err := recoveryFilter(vendor, kind); err != nil {
		return data, err
	}
	base := filepath.Base(name)
	if base == "." || base != name || strings.ContainsAny(base, "/\\:*?\"<>|") || strings.TrimSpace(base) != base || len(base) > 240 {
		return data, errors.New("材料文件名无效")
	}
	ext := strings.ToLower(filepath.Ext(base))
	mime := "application/xml"
	if kind == "xml" {
		if ext != ".xml" {
			return data, errors.New("请选择 ConfigTool 导出或技术支持返回的 XML 文件")
		}
		if err := cctvprov.ValidateRecoveryXML(raw); err != nil {
			return data, err
		}
	} else {
		if err := cctvprov.ValidateRecoveryQRImage(raw); err != nil {
			return data, err
		}
		_, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || (format == "jpeg" && ext != ".jpeg" && ext != ".jpg") || (format == "png" && ext != ".png") {
			return data, errors.New("图片扩展名与内容格式不符")
		}
		mime = "image/" + format
	}
	sum := sha256.Sum256(raw)
	return VendorRecoveryMaterial{Name: name, MIME: mime, Digest: hex.EncodeToString(sum[:]), Payload: base64.StdEncoding.EncodeToString(raw)}, nil
}

func (a *App) ImportVendorRecoveryMaterial(vendor, kind string) (VendorRecoveryMaterial, error) {
	var empty VendorRecoveryMaterial
	filter, err := recoveryFilter(vendor, kind)
	if err != nil {
		return empty, err
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: "读取原厂找回材料", Filters: []runtime.FileFilter{filter}})
	if err != nil || path == "" {
		return empty, err
	}
	f, err := os.Open(path)
	if err != nil {
		return empty, errors.New("无法打开所选文件")
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, vendorImageLimit+1))
	if err != nil {
		return empty, errors.New("未能完整读取材料")
	}
	return checkRecoveryMaterial(vendor, kind, filepath.Base(path), raw)
}

func (a *App) SaveVendorRecoveryMaterial(vendor, kind string, material VendorRecoveryMaterial) (string, error) {
	if len(material.Payload) > base64.StdEncoding.EncodedLen(vendorImageLimit) {
		return "", errors.New("材料超过大小上限")
	}
	raw, err := base64.StdEncoding.DecodeString(material.Payload)
	if err != nil {
		return "", errors.New("材料读取失败，请重新导入")
	}
	checked, err := checkRecoveryMaterial(vendor, kind, material.Name, raw)
	if err != nil {
		return "", err
	}
	if checked.Digest != material.Digest {
		return "", errors.New("材料校验和发生变化，请从原始文件重新导入")
	}
	filter, _ := recoveryFilter(vendor, kind)
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "原样另存找回材料", DefaultFilename: checked.Name, Filters: []runtime.FileFilter{filter}})
	if err != nil || path == "" {
		return "", err
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		return "", errors.New("保存失败，请另选可写目录")
	}
	return path, nil
}
