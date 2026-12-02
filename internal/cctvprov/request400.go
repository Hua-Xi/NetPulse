// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Request400 is the read-only application material for a single device.
// The .xml extension is part of the vendor workflow; the body is plain ASCII.
type Request400 struct {
	Serial    string `json:"serial"`
	Challenge string `json:"challenge"`
}

var shortSerial400 = regexp.MustCompile("^[A-Za-z0-9]{9}$")

func (r Request400) document() (string, []byte, error) {
	if len(r.Serial) != 36 || !shortSerial400.MatchString(r.Serial[27:]) {
		return "", nil, errors.New("需要 36 字节完整设备序列号，末尾 9 位须为字母或数字")
	}
	for _, ch := range []byte(r.Serial) {
		if ch < 0x21 || ch > 0x7e {
			return "", nil, errors.New("设备序列号含空白或非 ASCII 字符")
		}
	}
	if len(r.Challenge) != 176 || strings.ContainsAny(r.Challenge, "\r\n") {
		return "", nil, errors.New("设备返回的申请串不符合 176 字节格式")
	}
	if _, err := base64.StdEncoding.Strict().DecodeString(r.Challenge); err != nil {
		return "", nil, errors.New("设备申请串不是有效 Base64")
	}
	return r.Serial[27:] + ".xml", []byte(r.Challenge + r.Serial), nil
}

func Export400(items []Request400, bundle bool) (string, []byte, error) {
	if len(items) == 0 || len(items) > 64 {
		return "", nil, errors.New("请选择 1–64 份本轮申请")
	}
	if !bundle {
		if len(items) != 1 {
			return "", nil, errors.New("多份申请请选择 ZIP 导出")
		}
		return items[0].document()
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	used := make(map[string]bool)
	for _, item := range items {
		name, body, err := item.document()
		if err != nil {
			return "", nil, err
		}
		key := strings.ToLower(name)
		if used[key] {
			return "", nil, fmt.Errorf("短序列号文件名 %s 重复，请分开保存", name)
		}
		used[key] = true
		entry, err := zw.Create(name)
		if err != nil {
			return "", nil, err
		}
		if _, err = entry.Write(body); err != nil {
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return "海康400申请.zip", out.Bytes(), nil
}
