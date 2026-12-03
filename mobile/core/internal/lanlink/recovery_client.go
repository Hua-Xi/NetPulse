package lanlink

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"unicode"

	"netpulse.mobile/internal/recovery"
)

type Material struct {
	SHA256      string `json:"sha256"`
	ETag        string `json:"etag"`
	Vendor      string `json:"vendor"`
	VendorLabel string `json:"vendorLabel,omitempty"`
	IP          string `json:"ip,omitempty"`
	Serial      string `json:"serial,omitempty"`
	Source      string `json:"source"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	MediaType   string `json:"mediaType"`
	Size        int    `json:"size"`
}
type MaterialList struct {
	Documents []Material `json:"documents"`
}

func materialLimit(kind, typ string) int {
	switch {
	case kind == "xml" && typ == "application/xml":
		return recovery.XMLLimit
	case kind == "qr" && (typ == "image/png" || typ == "image/jpeg"):
		return recovery.ImageLimit
	}
	return 0
}

func (c *Client) materialBytes(ctx context.Context, path string, limit int, etag string) ([]byte, string, error) {
	res, err := c.callIfMatch(ctx, http.MethodGet, path, nil, etag)
	if err != nil {
		return nil, "", errors.New("无法读取已配对电脑的材料")
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 404:
		return nil, "", errors.New("电脑未共享该材料，或当前版本不支持找回材料共享")
	case 401, 403:
		return nil, "", errors.New("配对已失效，请在同网段直传中重新配对")
	case http.StatusPreconditionFailed, http.StatusPreconditionRequired:
		return nil, "", errors.New("电脑所选材料已更换或撤销，请重新读取材料目录")
	case 200:
		if etag != "" && res.Header.Get("ETag") != etag {
			return nil, "", errors.New("电脑返回的材料版本不匹配，请重新读取材料目录")
		}
	default:
		return nil, "", errors.New("电脑未能提供所选材料")
	}
	typ, _, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		return nil, "", errors.New("材料格式未标明")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return nil, "", errors.New("电脑返回的材料为空、损坏或过大")
	}
	return data, typ, nil
}

func (c *Client) RecoveryList(ctx context.Context) (MaterialList, error) {
	var out MaterialList
	data, typ, err := c.materialBytes(ctx, "recovery", 8192, "")
	if err != nil {
		return out, err
	}
	if typ != "application/json" || json.Unmarshal(data, &out) != nil || out.Documents == nil || len(out.Documents) > 2 {
		return MaterialList{}, errors.New("电脑返回的材料目录无效")
	}
	seen := map[string]bool{}
	for _, d := range out.Documents {
		if seen[d.Kind] || !d.valid() {
			return MaterialList{}, errors.New("材料目录包含无效或不完整的身份信息")
		}
		seen[d.Kind] = true
	}
	return out, nil
}

func hexID(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (d Material) valid() bool {
	if !hexID(d.SHA256) || len(d.ETag) != 66 || d.ETag[0] != '"' || d.ETag[65] != '"' || !hexID(d.ETag[1:65]) {
		return false
	}
	if d.Size < 1 || d.Size > materialLimit(d.Kind, d.MediaType) || d.Name == "" || len(d.Name) > 160 || strings.ContainsAny(d.Name, `/\`) {
		return false
	}
	if d.IP != "" {
		if ip, err := netip.ParseAddr(d.IP); err != nil || !ip.Is4() {
			return false
		}
	}
	if len(d.Vendor) > 64 || len(d.VendorLabel) > 96 || len(d.Serial) > 160 || len(d.Source) > 48 {
		return false
	}
	for _, s := range []string{d.Name, d.Serial, d.Vendor, d.VendorLabel, d.Source} {
		if strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Cf) }) >= 0 {
			return false
		}
	}
	return true
}

func (c *Client) RecoveryFile(ctx context.Context, d Material) ([]byte, string, error) {
	if !d.valid() {
		return nil, "", errors.New("请选择有效的材料目录项")
	}
	data, typ, err := c.materialBytes(ctx, "recovery/"+d.Kind, d.Size, d.ETag)
	if err != nil {
		return nil, "", err
	}
	digest := sha256.Sum256(data)
	if typ != d.MediaType || len(data) != d.Size || hex.EncodeToString(digest[:]) != d.SHA256 {
		return nil, "", errors.New("材料格式、长度或 SHA-256 摘要与目录不符，请重新读取目录")
	}
	if d.Kind == "xml" {
		var preview recovery.RecoveryPreview
		preview, err = recovery.InspectXML(data, d.Serial)
		if err == nil && preview.Format == "hikvision-400" && d.Vendor != "" && d.Vendor != "hikvision" {
			return nil, "", errors.New("所选材料标记的厂商与海康 400 申请文件不符")
		}
	} else {
		err = recovery.Image(data, typ)
	}
	if err != nil {
		return nil, "", err
	}
	return data, typ, nil
}
