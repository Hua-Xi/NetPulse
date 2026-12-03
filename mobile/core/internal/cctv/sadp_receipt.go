// SPDX-License-Identifier: GPL-3.0-only

package cctv

import (
	"bytes"
	"context"
	"errors"
	"net"
	"regexp"
	"strings"
	"unicode/utf8"

	"netpulse.mobile/internal/hik400"
	"netpulse.mobile/internal/recovery"
)

const sadpDatagramLimit = 65507

var ErrSADPReceiptRejected = errors.New("设备明确拒绝了本次操作")
var ErrSADPReceiptUnconfirmed = errors.New("结果待核对：写入已发出，请先核对设备状态")
var opaqueSADPReceipt = regexp.MustCompile(`^[A-Za-z0-9+/=_-]{16,}$`)

func SADPReceiptText(data []byte, serial string) (string, error) {
	if len(data) == 0 || len(data) > recovery.XMLLimit {
		return "", errors.New("请选择不超过 128 KiB 的非空回执文件")
	}
	text := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(text) || bytes.IndexByte(text, 0) != -1 {
		return "", errors.New("实验通道需要 UTF-8 回执文件")
	}
	p, err := recovery.InspectXML(data, "")
	if err == nil && strings.EqualFold(p.Root, "ExportFile") {
		return "", errors.New("这是大华 ConfigTool 导出文件，请选择海康官方回执")
	}
	if err == nil && p.Format == "hikvision-400" {
		return "", errors.New("这是导出的 400 申请文件，请选择海康返回的回执")
	}
	if err != nil {
		if p, err := recovery.InspectXML(data, serial); err == nil && p.Format == "hikvision-400" {
			return "", errors.New("这是导出的 400 申请文件，请选择海康返回的回执")
		}
		if !opaqueSADPReceipt.Match(bytes.TrimSpace(text)) {
			return "", errors.New("不识别此回执文件，请选择海康返回的 XML 或口令文件")
		}
	}
	if !hik400.ValidSerial(serial) {
		return "", errors.New("请重新发现并核对设备完整序列号")
	}
	if len(wireProbe(strings.Repeat("0", 36), "aa-bb-cc-dd-ee-ff", "reset", strings.Repeat("X", 44), string(text))) > sadpDatagramLimit {
		return "", errors.New("回执无法放入单个 SADP 数据报，未提交")
	}
	return string(text), nil
}

func WriteSADPReceipt(ctx context.Context, nic *net.Interface, mac string, source net.IP, serial, password string, data []byte) error {
	text, err := SADPReceiptText(data, serial)
	if err != nil {
		return err
	}
	if err := ValidateSADPWrite("activate", password, ""); err != nil {
		return err
	}
	return writeSADPSession(ctx, nic, mac, source, "reset", password, text, serial, false)
}

func SADPReceiptFormat(data []byte, serial string) (string, error) {
	if !hik400.ValidSerial(serial) {
		return "", errors.New("请重新发现并核对设备完整序列号")
	}
	preview, err := recovery.InspectXML(data, serial)
	if err == nil && preview.Format == "hikvision-receipt" {
		return preview.Format, nil
	}
	if _, err := SADPReceiptText(data, serial); err != nil {
		return "", err
	}
	return "experimental", nil
}

func WriteSADPPlainReceipt(ctx context.Context, nic *net.Interface, mac string, source net.IP, serial, password string, data []byte) error {
	format, err := SADPReceiptFormat(data, serial)
	if err != nil {
		return err
	}
	if format != "hikvision-receipt" {
		return errors.New("请导入海康发回的单行 Base64 回执")
	}
	if err := ValidateSADPWrite("activate", password, ""); err != nil {
		return err
	}
	return writeSADPSession(ctx, nic, mac, source, "reset", password, string(data), serial, true)
}
