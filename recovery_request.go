package main

import (
	"bytes"
	"encoding/base64"
	"errors"

	"netpulse/internal/cctvprov"
)

type CameraRecoveryFile struct {
	IP      string `json:"ip"`
	Serial  string `json:"serial"`
	Payload string `json:"payload"`
}

func (a *App) SaveRecoveryRequests(files []CameraRecoveryFile) (string, error) {
	if len(files) < 1 || len(files) > 64 {
		return "", errors.New("一次可以整理 1–64 份请求")
	}
	selected := make([]cctvprov.RecoveryFile, 0, len(files))
	for _, f := range files {
		if len(f.Payload) > base64.StdEncoding.EncodedLen(128<<10) {
			return "", errors.New("单份请求最多 128 KiB")
		}
		b, err := base64.StdEncoding.DecodeString(f.Payload)
		if err != nil {
			return "", errors.New("读取原厂请求失败")
		}
		selected = append(selected, cctvprov.RecoveryFile{IP: f.IP, Serial: f.Serial, XML: b})
	}
	var buf bytes.Buffer
	if err := cctvprov.PackRecovery(&buf, selected); err != nil {
		return "", err
	}
	return a.saveDocument("海康原厂找回请求", "zip", buf.Bytes())
}
