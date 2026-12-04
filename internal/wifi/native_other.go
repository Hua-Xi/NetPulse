//go:build !windows

package wifi

import (
	"context"
	"errors"
)

func scanNative(context.Context) (Report, error) {
	return Report{}, errors.New("Wi-Fi 雷达需要 Windows 无线网卡")
}
func Current(context.Context) (Connection, error) {
	return Connection{}, errors.New("漫游记录需要 Windows 无线网卡")
}
