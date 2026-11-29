//go:build !windows

package discovery

import (
	"context"
	"errors"
	"time"
)

func PassiveAvailable() bool { return false }
func listenFrames(context.Context, int, func(Device)) error {
	return errors.New("Npcap 监听需要 Windows")
}

func CaptureRadar(context.Context, int, []byte, func([]byte)) error {
	return errors.New("二层雷达需要 Windows Npcap")
}

func CaptureTraffic(context.Context, int, func([]byte, int)) error {
	return errors.New("需要 Windows Npcap")
}

func CapturePackets(context.Context, int, func([]byte, int, time.Time)) error {
	return errors.New("当前平台需要 Windows 和 Npcap 才能采集报文")
}
