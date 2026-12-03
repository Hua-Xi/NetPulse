package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image/png"
	"net/netip"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/discovery"
	"netpulse/internal/projectio"
)

type CameraRecoveryFile struct {
	IP      string `json:"ip"`
	Serial  string `json:"serial"`
	Payload string `json:"payload"`
	Source  string `json:"source,omitempty"`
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
	rows, e := discovery.ScanRecoveryCameras(ctx, index)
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
	if e != nil || len(b) > 128<<10 {
		return cctvprov.RecoveryFile{}, errors.New("读取原厂请求失败或超过 128 KiB")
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
	name := "找回材料"
	switch f.Source {
	case "operator-selected":
		name = "操作员选取的找回材料"
	case "vendor-export":
		name = "导出目录中的找回材料"
	case "device-response":
		name = "海康-SDK返回的找回材料"
	}
	if bytes.IndexByte(file.XML, '<') < 0 {
		return a.saveDocument(file.Serial[len(file.Serial)-9:], "xml", file.XML)
	}
	return a.saveDocument(name+"-"+file.Serial, "xml", file.XML)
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
	return a.saveDocument("设备找回请求", "zip", buf.Bytes())
}

// CameraRecoverySupport checks local adapter support without contacting a device.
func (a *App) CameraRecoverySupport(protocol, operation, firmware string) error {
	if protocol == "SADP" && operation == "reset" {
		// The desktop implements the official-code exchange. Firmware support is
		// determined by the device response when that exchange is performed.
		return nil
	}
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

// CameraSADPRequest reads one device's challenge directly on the chosen network.
func (a *App) CameraSADPRequest(index int, mac, ip, serial string) (cctvprov.SADPMaterial, error) {
	return a.readCameraRequest(index, mac, ip, serial, cctvprov.ReadSADPRequest)
}

// CameraSADPSDKRequest is an explicit fallback: a timed-out wire exchange may
// already have issued a challenge, so never repeat it through the SDK automatically.
func (a *App) CameraSADPSDKRequest(index int, mac, ip, serial string) (cctvprov.SADPMaterial, error) {
	return a.readCameraRequest(index, mac, ip, serial, cctvprov.ReadSADPSDKRequest)
}

func (a *App) readCameraRequest(index int, mac, ip, serial string, read func(context.Context, int, string, string, string) (cctvprov.SADPMaterial, error)) (cctvprov.SADPMaterial, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-sadp-request")
	if err != nil {
		return cctvprov.SADPMaterial{}, err
	}
	defer end()
	if !a.cameraRecoveryMu.TryLock() {
		return cctvprov.SADPMaterial{}, errors.New("另一项找回或重置操作正在进行，请等待结果")
	}
	defer a.cameraRecoveryMu.Unlock()
	return read(ctx, index, mac, ip, serial)
}

// CameraSADPReset submits an operator-supplied official code for one device.
func (a *App) CameraSADPReset(index int, mac, ip, serial, securityCode, password string) (string, error) {
	return a.resetSelectedCamera(index, mac, ip, serial, securityCode, password, cctvprov.ResetSADPPassword)
}

func (a *App) CameraSADPResetActivated(index int, mac, ip, serial, securityCode, password string) (string, error) {
	return a.resetSelectedCamera(index, mac, ip, serial, securityCode, password, cctvprov.ResetActivatedSADPPassword)
}

func (a *App) resetSelectedCamera(index int, mac, ip, serial, securityCode, password string, reset func(context.Context, int, string, string, string, string, string) error) (string, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-sadp-reset")
	if err != nil {
		return "", err
	}
	defer end()
	// A concurrent new challenge can invalidate the code mid-exchange.
	if !a.cameraRecoveryMu.TryLock() {
		return "", errors.New("另一项找回或重置操作正在进行，请等待结果")
	}
	defer a.cameraRecoveryMu.Unlock()
	err = reset(ctx, index, mac, ip, serial, securityCode, password)
	auditErr := a.auditAction(ctx, "camera-reset-receipt", err)
	if err == nil && auditErr != nil {
		return "本次现场流水未保存。", nil
	}
	return "", auditErr
}

// CheckRecoveryXML validates an imported vendor file before labeling it as a
// request in the UI. Saving and ZIP export independently repeat validation.
func (a *App) CheckRecoveryXML(f CameraRecoveryFile) (cctvprov.RecoveryPreview, error) {
	file, err := decodeRecoveryFile(f)
	if err != nil {
		return cctvprov.RecoveryPreview{}, err
	}
	if file.IP != "" {
		ip, err := netip.ParseAddr(file.IP)
		if err != nil || !ip.Is4() {
			return cctvprov.RecoveryPreview{}, errors.New("请选择有效的 IPv4 设备")
		}
	}
	return cctvprov.InspectRecoveryXML(file.XML, file.Serial)
}

func (a *App) ReadSADPExportFolder(ip, serial string) (CameraRecoveryFile, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择海康官方工具的 XML 导出目录"})
	if err != nil || dir == "" {
		return CameraRecoveryFile{}, err
	}
	f, err := cctvprov.ReadSADPExport(dir, ip, serial)
	if err != nil {
		return CameraRecoveryFile{}, err
	}
	return CameraRecoveryFile{IP: f.IP, Serial: f.Serial, Payload: base64.StdEncoding.EncodeToString(f.XML), Source: "vendor-export"}, nil
}

func checkedRecoveryPNG(encoded string) ([]byte, error) {
	const limit = 2 << 20
	if len(encoded) > base64.StdEncoding.EncodedLen(limit) {
		return nil, errors.New("二维码 PNG 上限为 2 MiB")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > limit {
		return nil, errors.New("二维码图片编码无效")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width > 1600 || cfg.Height > 1600 {
		return nil, errors.New("请选择长宽最多 1600 像素的 PNG")
	}
	if err = cctvprov.ValidateRecoveryQRImage(raw); err != nil {
		return nil, err
	}
	return raw, nil
}

func (a *App) CheckCameraRecoveryPNG(encoded string) error {
	_, err := checkedRecoveryPNG(encoded)
	return err
}

func recoveryPNGTitle(source string) (string, error) {
	switch source {
	case "original":
		return "操作员选取的找回二维码", nil
	case "wire":
		return "海康-SADP设备重置二维码", nil
	case "sdk":
		return "海康-SDK请求串二维码", nil
	case "email":
		return "海康-ISAPI找回邮箱二维码", nil
	case "manual":
		return "手工输入请求串二维码", nil
	case "unspecified":
		return "摄像头找回二维码", nil
	}
	return "", errors.New("请选择有效的二维码来源")
}

// SaveCameraRecoveryPNG keeps the selected original PNG bytes intact. The
// source controls the suggested filename; a decoded symbol cannot attest ownership.
func (a *App) SaveCameraRecoveryPNG(encoded, source string) (string, error) {
	title, err := recoveryPNGTitle(source)
	if err != nil {
		return "", err
	}
	raw, err := checkedRecoveryPNG(encoded)
	if err != nil {
		return "", err
	}
	return a.saveDocument(title, "png", raw)
}

// SaveHik400Requests exports the already collected challenges without querying the cameras again.
func (a *App) SaveHik400Requests(items []cctvprov.Request400, bundle bool) (string, error) {
	name, data, err := cctvprov.Export400(items, bundle)
	if err != nil {
		return "", err
	}
	defer clear(data)
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{Title: "保存海康 400 申请", DefaultFilename: name, Filters: []runtime.FileFilter{{DisplayName: "设备找回申请", Pattern: "*" + filepath.Ext(name)}}})
	if err != nil || path == "" {
		return "", err
	}
	return path, projectio.Write(path, data)
}

func (a *App) CameraSADPReceiptSDKAvailable() bool {
	return cctvprov.SADPReceiptSDKAvailable()
}

func (a *App) CheckCameraSADPReceipt(file CameraRecoveryFile) error {
	material, err := decodeRecoveryFile(file)
	if err != nil {
		return err
	}
	defer clear(material.XML)
	return cctvprov.CheckSADPReceipt(material.XML, file.Serial)
}

func (a *App) CameraSADPReceiptReset(index int, mac, ip, serial, payload, password string, official bool, confirmed bool) (string, error) {
	if !confirmed {
		return "", errors.New("请先确认提交本次回执")
	}
	file, err := decodeRecoveryFile(CameraRecoveryFile{IP: ip, Serial: serial, Payload: payload})
	if err != nil {
		return "", err
	}
	defer clear(file.XML)
	return a.resetSelectedCamera(index, mac, ip, serial, "", password, func(ctx context.Context, index int, mac, ip, serial, unused, password string) error {
		if official {
			return cctvprov.ResetSADPReceiptSDK(ctx, index, mac, ip, serial, file.XML, password)
		}
		return cctvprov.ResetSADPReceipt(ctx, index, mac, ip, serial, file.XML, password)
	})
}

func (a *App) CameraSADPActivate(index int, mac, ip, serial, password string, confirmed bool) (string, error) {
	if !confirmed {
		return "", errors.New("请先确认激活所选设备")
	}
	return a.resetSelectedCamera(index, mac, ip, serial, "", password,
		func(ctx context.Context, index int, mac, ip, serial, _, password string) error {
			return cctvprov.ActivateSADPDevice(ctx, index, mac, ip, serial, password)
		})
}

func (a *App) CameraSADPPlainReceiptReset(index int, mac, ip, serial, payload, password string, confirmed bool) (string, error) {
	if !confirmed {
		return "", errors.New("请先确认提交本次官方回执")
	}
	file, err := decodeRecoveryFile(CameraRecoveryFile{IP: ip, Serial: serial, Payload: payload})
	if err != nil {
		return "", err
	}
	defer clear(file.XML)
	return a.resetSelectedCamera(index, mac, ip, serial, "", password,
		func(ctx context.Context, index int, mac, ip, serial, _, password string) error {
			return cctvprov.ResetSADPPlainReceipt(ctx, index, mac, ip, serial, file.XML, password)
		})
}

func (a *App) CameraSADPReceiptFormat(file CameraRecoveryFile) (string, error) {
	material, err := decodeRecoveryFile(file)
	if err != nil {
		return "", err
	}
	defer clear(material.XML)
	if err := cctvprov.CheckSADPReceipt(material.XML, file.Serial); err != nil {
		return "", err
	}
	preview, err := cctvprov.InspectRecoveryXML(material.XML, file.Serial)
	if err != nil {
		return "unknown", nil
	}
	return preview.Format, nil
}

// CameraSADPNetworkSDK submits a confirmed static address through the operator's installed SDK.
func (a *App) CameraSADPNetworkSDK(index int, mac, ip, serial, password, next, mask, gateway string, confirmed bool) (string, error) {
	if !confirmed {
		return "", errors.New("请先确认海康 SDK 改参")
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-sadp-network")
	if err != nil {
		return "", err
	}
	defer end()
	if !a.cameraRecoveryMu.TryLock() {
		return "", errors.New("另一项海康设备操作正在进行")
	}
	defer a.cameraRecoveryMu.Unlock()
	device := cctvprov.Device{IP: ip, MAC: mac, Vendor: "hikvision"}
	change := cctvprov.Change{StartIP: next, Mask: mask, Gateway: gateway}
	err = cctvprov.ConfigureSADPNetworkSDK(ctx, index, device, serial, password, change)
	auditErr := a.auditAction(ctx, "camera-sadp-network", err)
	if err == nil && auditErr != nil {
		return "设备已确认改参，本次现场流水未保存。请重新发现设备。", nil
	}
	if auditErr != nil {
		return "", auditErr
	}
	return "设备已确认改参。请重新发现设备并核对新地址。", nil
}
