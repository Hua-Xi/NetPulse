package cctv

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/http"
	"strings"
)

// Hikvision ISAPI General Application Developer Guide §§15.7.32, 16.1.116.
// Only return the requested QR payload. The same document can contain private email addresses.
func (c *camera) recoveryQR(ctx context.Context) (map[string]string, error) {
	if c.Vendor != "hikvision" || strings.TrimSpace(c.User) == "" || c.Password == "" {
		return nil, errors.New("请选择单台海康设备，填写已授权的管理员账号和原密码")
	}
	c.requireLogin = true
	b, err := c.request(ctx, http.MethodGet, "/ISAPI/Security/capabilities", "", nil, 64<<10)
	if err != nil {
		return nil, err
	}
	var capabilities struct {
		Supported bool `xml:"isSupportSecurityEmail"`
	}
	if xml.Unmarshal(b, &capabilities) != nil || !capabilities.Supported {
		return nil, errors.New("设备未声明支持恢复邮箱，请在原厂忘记密码窗口导出设备请求")
	}
	b, err = c.request(ctx, http.MethodGet, "/ISAPI/Security/email/qrCode?format=json", "", nil, 64<<10)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data struct {
			Info []struct {
				QR string `json:"qrCode"`
			} `json:"SecurityInformation"`
		} `json:"SecurityEmailQrCode"`
	}
	if json.Unmarshal(b, &reply) != nil || len(reply.Data.Info) != 1 {
		return nil, errors.New("设备未返回唯一的恢复邮箱二维码")
	}
	qr := reply.Data.Info[0].QR
	if len(qr) == 0 || len(qr) > 1024 || strings.IndexFunc(qr, func(r rune) bool { return r < 32 || r > 126 }) >= 0 {
		return nil, errors.New("设备返回的二维码内容为空或格式不受支持")
	}
	return map[string]string{"code": qr}, nil
}
