// SPDX-License-Identifier: GPL-3.0-only
// Package hik400 validates Hikvision requests and opaque vendor receipts.
package hik400

import (
	"bytes"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

const miniProgramQRPrefix = "https://support.hikvision.com/online?code="

var (
	serialPattern  = regexp.MustCompile(`^[!-~]{7,55}[A-Za-z0-9]{9}$`)
	shortResetCode = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
	qrModel        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,95}$`)
	modelStart     = regexp.MustCompile(`^[A-Za-z0-9]`)
)

func ValidSerial(s string) bool { return serialPattern.MatchString(s) }

func ValidateChallenge(s string) error {
	return validateBase64(s, 16, "申请串")
}

func ValidateReceipt(s string) error {
	return validateBase64(s, 32, "官方回执")
}

// ValidateResetCode accepts either the short official code or a pasted receipt.
func ValidateResetCode(s string) error {
	if shortResetCode.MatchString(s) || ValidateReceipt(s) == nil {
		return nil
	}
	return errors.New("请输入 8 位安全码或海康官方单行长口令")
}

// EncryptStringQR leaves the original challenge available for the 400 document.
func EncryptStringQR(model, challenge, serial string) string {
	model, serial = strings.TrimSpace(model), strings.TrimSpace(serial)
	if !qrModel.MatchString(model) || !ValidSerial(serial) || ValidateChallenge(challenge) != nil {
		return challenge
	}
	return miniProgramQRPrefix + model + "**" + challenge + serial
}

// GetCodeQR wraps the original vendor challenge for the Hikvision Mini Program.
func GetCodeQR(model, challenge string) string {
	model = strings.TrimSpace(model)
	if !qrModel.MatchString(model) || ValidateChallenge(challenge) != nil {
		return challenge
	}
	return miniProgramQRPrefix + "B:" + model + "**" + challenge
}

func validateBase64(s string, minimum int, what string) error {
	if len(s) < minimum || len(s) > 2048 || strings.ContainsAny(s, "\r\n") {
		return errors.New(what + "须为规定长度的单行 Base64")
	}
	if _, err := base64.StdEncoding.Strict().DecodeString(s); err != nil {
		if _, err := base64.RawStdEncoding.Strict().DecodeString(s); err != nil {
			return errors.New(what + "不是有效 Base64")
		}
	}
	return nil
}

// Split keeps both fields verbatim. There is no on-disk separator. A full serial
// from the selected device supplies the boundary; a standalone import requires
// either valid Base64 padding or a unique model prefix at a valid boundary.
func Split(raw []byte, expectedSerial string) (string, string, error) {
	if len(raw) < 16+16 || len(raw) > 2048+64 || bytes.IndexByte(raw, '<') >= 0 {
		return "", "", errors.New("文件不符合海康 400 纯文本申请格式")
	}
	text := string(raw)
	if expectedSerial != "" {
		if ValidSerial(expectedSerial) && strings.HasSuffix(text, expectedSerial) {
			code := text[:len(text)-len(expectedSerial)]
			if ValidateChallenge(code) == nil {
				return code, expectedSerial, nil
			}
		}
		return "", "", errors.New("请核对 400 申请格式和所选设备的完整序列号")
	}
	// Canonical Base64 padding is a delimiter even for an unfamiliar model.
	// Requiring a model letter or digit after it excludes excess '=' bytes.
	if pad := strings.IndexByte(text, '='); pad >= 0 {
		after := pad + 1
		if after < len(text) && text[after] == '=' {
			after++
		}
		code, sn := text[:after], text[after:]
		if modelStart.MatchString(sn) && ValidSerial(sn) && ValidateChallenge(code) == nil {
			return code, sn, nil
		}
	}
	var split int
	for i := max(16, len(text)-64); i <= min(2048, len(text)-16); i++ {
		sn := text[i:]
		if !strings.EqualFold(sn[:3], "DS-") && !strings.EqualFold(sn[:4], "iDS-") {
			continue
		}
		if ValidSerial(sn) && ValidateChallenge(text[:i]) == nil {
			if split != 0 {
				return "", "", errors.New("400 申请串与序列号的边界不明确，请核对设备完整序列号")
			}
			split = i
		}
	}
	if split == 0 {
		return "", "", errors.New("无法识别海康 400 申请串和完整序列号")
	}
	return text[:split], text[split:], nil
}
