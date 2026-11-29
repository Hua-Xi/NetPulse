//go:build !windows

package mystery

import (
	"context"
	"errors"
)

func local(ctx context.Context, q Request) Report {
	return Report{Findings: []Finding{{q.Mode, "本机设置", "info", "请在 Windows 电脑读取共享策略和网卡节能设置"}}}
}
func disconnect(context.Context, string) error { return errors.New("断开共享仅支持 Windows") }
func ncsiDefaults() (string, string, string) {
	return "http://www.msftconnecttest.com/connecttest.txt", "Microsoft Connect Test", ""
}
