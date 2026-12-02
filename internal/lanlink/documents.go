// Package lanlink implements the NetPulse Mobile 1.2.1 paired LAN protocol.
package lanlink

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"

	"netpulse/internal/playbook"
	"netpulse/internal/projectio"
)

const Limit = 16 << 20

var names = map[string]string{"site": "现场.netpulse.json", "playbook": "排障.netpulse-playbook.json", "dxf": "平面图.dxf"}

func Validate(kind string, data []byte) error {
	if len(data) == 0 || len(data) > Limit {
		return errors.New("文档为空或超过 16 MiB")
	}
	switch kind {
	case "site":
		_, err := projectio.Decode(data)
		return err
	case "playbook":
		_, err := playbook.ParseTree(data)
		return err
	case "dxf":
		return validateDXF(data)
	default:
		return errors.New("不支持此文档类型")
	}
}

// Validate the textual container without altering the drawing's original encoding.
func validateDXF(data []byte) error {
	invalid := errors.New("请选择包含 SECTION 和 EOF 的文本 DXF")
	if bytes.IndexByte(data, 0) >= 0 {
		return invalid
	}
	scanner := bufio.NewScanner(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	section := false
	for scanner.Scan() {
		raw := bytes.TrimSpace(scanner.Bytes())
		if len(raw) == 0 {
			continue
		}
		groupZero := bytes.Equal(raw, []byte("0"))
		if !scanner.Scan() {
			break
		}
		if !groupZero {
			continue
		}
		switch string(bytes.TrimSpace(scanner.Bytes())) {
		case "SECTION":
			section = true
		case "EOF":
			if !section {
				return invalid
			}
			for scanner.Scan() {
				if len(bytes.TrimSpace(scanner.Bytes())) != 0 {
					return invalid
				}
			}
			return scanner.Err()
		}
	}
	return invalid
}

func Name(kind string) string { return names[kind] }

func Read(path string, kind string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, Limit+1))
	if err != nil {
		return nil, err
	}
	if err = Validate(kind, data); err != nil {
		return nil, err
	}
	return data, nil
}

func Received(dir, kind string) ([]byte, error) {
	if Name(kind) == "" {
		return nil, errors.New("未知文档类型")
	}
	return Read(filepath.Join(dir, Name(kind)), kind)
}
