//go:build !windows

package autoheal

import "errors"

func proxyOptions(*uint32, uint32) (uint32, error) {
	return 0, errors.New("系统代理修改仅支持 Windows")
}
