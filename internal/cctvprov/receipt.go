package cctvprov

import (
	"context"
	"strings"
)

type receiptKey struct{}

func receipt(ctx context.Context, operation string, reply []byte) {
	r, _ := ctx.Value(receiptKey{}).(*Result)
	if r == nil {
		return
	}
	field := map[string]string{"SystemReboot": "软重启", "SetVideoEncoderConfiguration": "视频编码", "SetHostname": "设备主机名", "SetScopes": "设备名称", "SetUser": "登录密码", "SetNTP": "NTP 服务器", "SetSystemDateAndTime": "NTP 校时模式", "SetDNS": "DNS", "SetNetworkDefaultGateway": "默认网关", "SetNetworkInterfaces": "设备 IP 和掩码", "CreateOSD": "画面水印", "SetOSD": "画面水印", "DeleteOSD": "关闭时间水印", "overlay": "通道名或水印"}[operation]
	if field != "" {
		r.Applied = append(r.Applied, field)
	}
	if operation == "SetUser" {
		r.PasswordChanged = true
	}
	if operation == "SetNetworkInterfaces" {
		v := first(reply, "RebootNeeded", "")
		r.RebootNeeded = v == "true" || v == "1"
	}
}
func validHostname(s string) bool {
	if len(s) == 0 || len(s) > 63 || strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return false
	}
	for _, r := range s {
		if r != '-' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') {
			return false
		}
	}
	return true
}
