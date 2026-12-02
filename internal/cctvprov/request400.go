// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
)

// Request400 is the read-only application material for a single device.
// The .xml extension is part of the vendor workflow; the body is plain ASCII.
type Request400 struct {
	Serial    string `json:"serial"`
	Challenge string `json:"challenge"`
}

var reservedFolder400 = regexp.MustCompile(`(?i)^(CON|CONIN\$|CONOUT\$|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(\.|$)`)
var shortSerial400 = regexp.MustCompile("^[A-Za-z0-9]{9}$")

func (r Request400) document() (string, []byte, error) {
	n := len(r.Serial)
	if n < 16 || n > 64 || !shortSerial400.MatchString(r.Serial[n-9:]) {
		return "", nil, errors.New("完整序列号须为 16–64 个可见 ASCII 字符，末尾 9 位须为英文字母或数字")
	}
	for _, ch := range []byte(r.Serial) {
		if ch < 0x21 || ch > 0x7e {
			return "", nil, errors.New("设备序列号含空白或非 ASCII 字符")
		}
	}
	if err := validateWireChallenge(r.Challenge); err != nil {
		return "", nil, err
	}
	return r.Serial[n-9:] + ".xml", []byte(r.Challenge + r.Serial), nil
}

func validateWireChallenge(value string) error {
	if len(value) < 64 || len(value) > 2048 || strings.ContainsAny(value, "\r\n") {
		return errors.New("申请串须为 64–2048 字节的单行 Base64")
	}
	if _, err := base64.StdEncoding.Strict().DecodeString(value); err != nil {
		if _, rawErr := base64.RawStdEncoding.Strict().DecodeString(value); rawErr != nil {
			return errors.New("设备申请串不是有效 Base64")
		}
	}
	return nil
}

// folder400 keeps ordinary serials readable on Windows. Escape the literal
// '%' as well, so decoding always recovers the exact original serial.
func folder400(serial string, caseCollision bool) string {
	const hex = "0123456789ABCDEF"
	reserved := reservedFolder400.MatchString(serial)
	var b strings.Builder
	for i := 0; i < len(serial); i++ {
		c := serial[i]
		doubleDot := c == '.' && (i > 0 && serial[i-1] == '.' || i+1 < len(serial) && serial[i+1] == '.')
		if caseCollision || reserved && i == 0 || doubleDot || strings.IndexByte(`%<>:"/\|?*`, c) >= 0 {
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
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
	type document struct {
		name   string
		serial string
		body   []byte
	}
	docs := make([]document, 0, len(items))
	counts := map[string]int{}
	serials := map[string]bool{}
	foldedSerials := map[string]int{}
	for _, item := range items {
		name, body, err := item.document()
		if err != nil {
			return "", nil, err
		}
		serial := item.Serial
		foldedSerials[strings.ToLower(serial)]++
		if serials[serial] {
			return "", nil, errors.New("完整序列号重复，请核对所选设备后导出")
		}
		serials[serial] = true
		counts[strings.ToLower(name)]++
		docs = append(docs, document{name, item.Serial, body})
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, doc := range docs {
		name := doc.name
		if counts[strings.ToLower(name)] > 1 {
			name = folder400(doc.serial, foldedSerials[strings.ToLower(doc.serial)] > 1) + "/" + name
		}
		entry, err := zw.Create(name)
		if err != nil {
			return "", nil, err
		}
		if _, err = entry.Write(doc.body); err != nil {
			return "", nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return "", nil, err
	}
	return "海康400申请.zip", out.Bytes(), nil
}
