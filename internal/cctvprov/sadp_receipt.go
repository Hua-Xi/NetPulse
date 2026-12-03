// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"unicode/utf8"

	"netpulse/internal/hik400"
)

const receiptLimit = 128 << 10
const sadpDatagramLimit = 65507

var opaqueSADPReceipt = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{16,}$`)

// CheckSADPReceipt distinguishes an exported 400 request from a returned file.
// The device or SDK is responsible for authenticating the authorization.
func CheckSADPReceipt(data []byte, serial string) error {
	if len(data) == 0 || len(data) > receiptLimit {
		return errors.New("请选择不超过 128 KiB 的非空回执文件")
	}
	if result, err := InspectRecoveryXML(data, ""); err == nil {
		if strings.EqualFold(result.Root, "ExportFile") {
			return errors.New("这是大华 ConfigTool 导出文件，请选择海康官方回执")
		}
		if result.Format == "xml" && serial != "" {
			_, err := InspectRecoveryXML(data, serial)
			return err
		}
		if result.Format == "hikvision-400" {
			return errors.New("这是导出的 400 申请文件，请选择海康返回的回执")
		}
		return nil
	}
	if result, err := InspectRecoveryXML(data, serial); err == nil && result.Format == "hikvision-400" {
		return errors.New("这是导出的 400 申请文件，请选择海康返回的回执")
	}
	text := bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	if !opaqueSADPReceipt.Match(text) {
		return errors.New("不识别此回执文件，请选择海康返回的 XML 或口令文件")
	}
	return nil
}

func ResetSADPPlainReceipt(ctx context.Context, index int, mac, ip, serial string, data []byte, password string) error {
	preview, err := InspectRecoveryXML(data, serial)
	if err != nil || preview.Format != "hikvision-receipt" || hik400.ValidateReceipt(string(data)) != nil {
		return errors.New("请选择 32–2048 字节的单行官方 Base64 回执，不能使用申请文件")
	}
	return resetSelectedPassword(ctx, index, mac, ip, serial, string(data), password, false, true, "reset")
}

func ResetSADPReceipt(ctx context.Context, index int, mac, ip, serial string, data []byte, password string) error {
	if err := CheckSADPReceipt(data, serial); err != nil {
		return err
	}
	text := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(text) || bytes.IndexByte(text, 0) != -1 {
		return errors.New("内置回执重置需要 UTF-8 文件，可用 Windows 官方 SDK 提交原文件")
	}
	if len(text) > sadpDatagramLimit {
		return errors.New("回执无法放入单个 SADP 数据报，未提交")
	}
	return resetSelectedPassword(ctx, index, mac, ip, serial, string(text), password, false, true, "reset")
}
