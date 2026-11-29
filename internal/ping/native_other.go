//go:build !windows

package ping

import "context"

func nativeProbe(_ context.Context, _ Config, s Sample) Sample {
	s.Status = "error"
	s.Error = "本版本原生 ICMP/MTR 引擎面向 Windows；当前系统可使用 TCP 或 HTTP 探测"
	return s
}
