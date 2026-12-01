package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"time"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/discovery"
)

type CameraRecoveryFile struct {
	IP      string `json:"ip"`
	Serial  string `json:"serial"`
	Payload string `json:"payload"`
}

type RecoveryCandidate struct {
	Details  discovery.Device `json:"details"`
	Model    string           `json:"model"`
	Protocol string           `json:"protocol"`
	IP       string           `json:"ip"`
	MAC      string           `json:"mac"`
	Serial   string           `json:"serial"`
	Firmware string           `json:"firmware"`
	Index    int              `json:"index"`
}

func (a *App) CameraRecoveryCandidates() []RecoveryCandidate {
	last := a.DiscoveryLast()
	return recoveryCandidates(last.Devices, last.Index)
}
func recoveryCandidates(devices []discovery.Device, index int) []RecoveryCandidate {
	list := []RecoveryCandidate{}
	for _, d := range devices {
		for _, p := range d.Protocols {
			if (p == "SADP" || p == "DHIP") && d.IP != "" && d.MAC != "" {
				n := d.Interface
				if n == 0 {
					n = index
				}
				list = append(list, RecoveryCandidate{Details: d, Model: d.Model, Protocol: p, IP: d.IP, MAC: d.MAC, Serial: d.Serial, Firmware: d.Firmware, Index: n})
				break
			}
		}
	}
	return list
}
func (a *App) ScanRecoveryCameras(index int) ([]RecoveryCandidate, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "camera-recovery-scan")
	if e != nil {
		return nil, e
	}
	defer end()
	rows, e := discovery.ScanCameras(ctx, index)
	if e != nil {
		return nil, e
	}
	return recoveryCandidates(rows, index), nil
}

func (a *App) InspectCameraSADP(index int, mac, ip string) (cctvprov.SADPObservation, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "camera-sadp-inquiry")
	if e != nil {
		return cctvprov.SADPObservation{}, e
	}
	defer end()
	return cctvprov.InspectSADP(ctx, index, mac, ip)
}

// CameraRecoveryQR only uses the explicitly selected management endpoint.
func (a *App) CameraRecoveryQR(nic int, device cctvprov.Device, login cameradesk.Login) (string, error) {
	ctx, end, e := a.fieldJobs.begin(a.ctx, "camera-recovery-qr")
	if e != nil {
		return "", e
	}
	defer end()
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	if device.Vendor != "hikvision" {
		return "", errors.New("请选择一台海康设备")
	}
	if e = discovery.ConfirmCamera(ctx, nic, "SADP", device.IP, device.MAC); e != nil {
		return "", e
	}
	cred, e := cameradesk.Credentials(ctx, a.store, device, login)
	if e != nil {
		return "", e
	}
	return cctvprov.RecoveryQR(ctx, device, cred)
}

func decodeRecoveryFile(f CameraRecoveryFile) (cctvprov.RecoveryFile, error) {
	if len(f.Payload) > base64.StdEncoding.EncodedLen(128<<10) {
		return cctvprov.RecoveryFile{}, errors.New("单份请求最多 128 KiB")
	}
	b, e := base64.StdEncoding.DecodeString(f.Payload)
	if e != nil {
		return cctvprov.RecoveryFile{}, errors.New("读取原厂请求失败")
	}
	return cctvprov.RecoveryFile{IP: f.IP, Serial: f.Serial, XML: b}, nil
}

func (a *App) SaveOriginalRecoveryXML(f CameraRecoveryFile) (string, error) {
	file, e := decodeRecoveryFile(f)
	if e != nil {
		return "", e
	}
	if e = cctvprov.ValidateRecoveryFiles([]cctvprov.RecoveryFile{file}); e != nil {
		return "", e
	}
	return a.saveDocument("原厂请求-"+file.Serial, "xml", file.XML)
}

func (a *App) SaveRecoveryRequests(files []CameraRecoveryFile) (string, error) {
	if len(files) < 1 || len(files) > 64 {
		return "", errors.New("一次可以整理 1–64 份请求")
	}
	selected := make([]cctvprov.RecoveryFile, 0, len(files))
	for _, f := range files {
		file, err := decodeRecoveryFile(f)
		if err != nil {
			return "", err
		}
		selected = append(selected, file)
	}
	var buf bytes.Buffer
	if err := cctvprov.PackRecovery(&buf, selected); err != nil {
		return "", err
	}
	return a.saveDocument("海康原厂找回请求", "zip", buf.Bytes())
}

// CameraRecoverySupport checks local adapter support without contacting a device.
func (a *App) CameraRecoverySupport(protocol, operation, firmware string) error {
	adapter, e := discovery.CameraProtocol(protocol)
	if e != nil {
		return e
	}
	switch operation {
	case "reset", "network", "activate":
	default:
		return errors.New("请选择改地址、密码重置或激活")
	}
	return adapter.CheckSupport(operation, firmware)
}
