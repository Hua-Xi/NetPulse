//go:build !windows

package envcheck

import "errors"

func bestInterface() int            { return 0 }
func readWiFi(string) (WiFi, error) { return WiFi{}, errors.New("当前平台没有 Windows WLAN API") }
func ReadProxy() (ProxyState, error) {
	return ProxyState{}, errors.New("系统代理检查仅支持 Windows")
}
