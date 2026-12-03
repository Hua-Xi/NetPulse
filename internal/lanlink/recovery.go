// SPDX-License-Identifier: GPL-3.0-only
package lanlink

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"netpulse/internal/cctvprov"
)

const MaxRecoveryImage = 2 << 20
const MaxRecoveryXML = 128 << 10

// RecoveryOrigin describes how the operator obtained a material and the device
// selected in the desktop UI. It does not authenticate the issuing device.
type RecoveryOrigin struct {
	Vendor      string `json:"vendor"`
	VendorLabel string `json:"vendorLabel,omitempty"`
	Source      string `json:"source"`
	IP          string `json:"ip,omitempty"`
	Serial      string `json:"serial,omitempty"`
}

func (o RecoveryOrigin) validate() error {
	switch o.Vendor {
	case "hikvision", "dahua", "tplink", "vigi", "mercury", "uniview", "xiongmai":
	default:
		return errors.New("请选择材料来源厂商")
	}
	switch o.Source {
	case "operator-selected", "device-response", "vendor-export":
	default:
		return errors.New("请标明材料获取来源")
	}
	if o.IP != "" {
		a, e := netip.ParseAddr(o.IP)
		if e != nil || !a.Is4() || a.IsMulticast() || a.IsUnspecified() {
			return errors.New("关联设备 IP 无效")
		}
	}
	if len(o.Serial) > 128 || len(o.VendorLabel) > 96 || strings.IndexFunc(o.Serial+o.VendorLabel, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return errors.New("关联序列号或产品线过长，或含控制字符")
	}
	return nil
}

type RecoveryItem struct {
	RecoveryOrigin
	SHA256    string `json:"sha256"`
	ETag      string `json:"etag"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
	MediaType string `json:"mediaType"`
	Size      int    `json:"size"`
}
type recoveryMaterial struct {
	meta RecoveryItem
	data []byte
}

func recoveryMeta(kind string, who RecoveryOrigin, data []byte) (RecoveryItem, error) {
	meta := RecoveryItem{RecoveryOrigin: who}
	if e := who.validate(); e != nil {
		return meta, e
	}
	meta.Kind, meta.Size = kind, len(data)
	baseName := "NetPulse-" + who.Vendor + "-" + who.Source
	switch kind {
	case "xml":
		if len(data) > MaxRecoveryXML {
			return meta, errors.New("XML 超过 128 KiB")
		}
		if e := cctvprov.ValidateRecoveryFiles([]cctvprov.RecoveryFile{{IP: who.IP, Serial: who.Serial, XML: data}}); e != nil {
			return meta, e
		}
		if who.Vendor != "hikvision" && bytes.IndexByte(data, '<') < 0 {
			return meta, errors.New("所选厂商与海康 400 申请文件不符")
		}
		meta.Name, meta.MediaType = baseName+".xml", "application/xml"
	case "qr":
		if len(data) == 0 || len(data) > MaxRecoveryImage {
			return meta, errors.New("二维码图片超过 2 MiB 或为空")
		}
		cfg, format, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || (format != "png" && format != "jpeg") || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 1600 || cfg.Height > 1600 {
			return meta, errors.New("需要 1600 × 1600 像素以内的 PNG 或 JPEG 二维码")
		}
		if e = cctvprov.ValidateRecoveryQRImage(data); e != nil {
			return meta, e
		}
		meta.Name, meta.MediaType = baseName+"."+format, "image/"+format
	default:
		return meta, errors.New("请从设备找回页选择原厂 XML 或二维码")
	}
	// Each publication is a distinct authorization, even if the exact same
	// bytes are re-associated with a different device or shared again later.
	var generation [32]byte
	if _, e := rand.Read(generation[:]); e != nil {
		return meta, e
	}
	sum := sha256.Sum256(data)
	meta.SHA256 = hex.EncodeToString(sum[:])
	meta.ETag = fmt.Sprintf(`"%x"`, generation)
	return meta, nil
}

// PublishRecovery binds the operator's confirmation to the same paired peer
// and session that was shown in the dialog. These bytes never enter the inbox.
func (h *Receiver) PublishRecovery(kind string, who RecoveryOrigin, data []byte, origin, peer, pin string) error {
	meta, e := recoveryMeta(kind, who, data)
	if e != nil {
		return e
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if origin != "http://"+h.host || pin != h.code || !h.peer.IsValid() || peer != h.peer.String() || !time.Now().Before(h.until) {
		return errors.New("配对已变化，请核对工程宝后重新确认")
	}
	if h.recovery == nil {
		h.recovery = make(map[string]recoveryMaterial)
	}
	clear(h.recovery[kind].data)
	h.recovery[kind] = recoveryMaterial{meta, bytes.Clone(data)}
	return nil
}

func (h *Receiver) RevokeRecovery() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for k, item := range h.recovery {
		clear(item.data)
		delete(h.recovery, k)
	}
}

func (h *Receiver) recoveryListLocked() []RecoveryItem {
	list := []RecoveryItem{}
	for _, k := range []string{"xml", "qr"} {
		if item, ok := h.recovery[k]; ok {
			list = append(list, item.meta)
		}
	}
	return list
}

func (h *Receiver) serveRecovery(w http.ResponseWriter, r *http.Request, path string) {
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	h.mu.Lock()
	if path == "recovery" {
		items := h.recoveryListLocked()
		h.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Documents []RecoveryItem `json:"documents"`
		}{items})
		return
	}
	expected := r.Header.Values("If-Match")
	if len(expected) == 0 {
		h.mu.Unlock()
		http.Error(w, "请刷新材料清单，核对设备后重新下载", http.StatusPreconditionRequired)
		return
	}
	item, ok := h.recovery[strings.TrimPrefix(path, "recovery/")]
	if len(expected) != 1 || !ok || expected[0] != item.meta.ETag {
		h.mu.Unlock()
		http.Error(w, "材料已被替换、撤销或重新共享，请重新核对设备", http.StatusPreconditionFailed)
		return
	}
	// Revoking the slot can now clear the retained buffer without racing with
	// an in-flight response. Stop closes active network connections.
	data := bytes.Clone(item.data)
	h.mu.Unlock()
	defer clear(data)
	w.Header().Set("ETag", item.meta.ETag)
	w.Header().Set("Content-Type", item.meta.MediaType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", item.meta.Name))
	w.Write(data)
}
