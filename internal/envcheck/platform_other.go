//go:build !windows

package envcheck

import (
	"context"
	"errors"
)

func enrichInterfaces(items []Adapter) error {
	for i := range items {
		items[i].physical = items[i].MAC != ""
	}
	return nil
}

func ARP(ctx context.Context) (map[string]string, error) {
	if err := ctx.Err(); err != nil {
		return map[string]string{}, err
	}
	return map[string]string{}, errors.New("当前平台不支持 Windows 原生 ARP 缓存读取")
}

func inspectPlatform() platformInfo {
	return platformInfo{checks: []CheckResult{
		{"Windows ICMP API", "warn", "本平台不支持 Windows 原生 ICMP；使用 TCP / HTTP 探测，MTR 需在 Windows 运行"},
		{"WebView2", "info", "仅 Windows 桌面壳使用 WebView2；CLI 可独立运行"},
		{"Npcap（可选）", "info", "本平台不检查 Npcap；基础 TCP / HTTP 探测无需抓包驱动"},
	}}
}

func ARPForInterface(ctx context.Context, index int) (map[string]string, error) { return ARP(ctx) }
