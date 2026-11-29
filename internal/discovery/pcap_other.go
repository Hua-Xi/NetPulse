//go:build !windows

package discovery

import (
	"context"
	"errors"
)

func PassiveAvailable() bool { return false }
func listenFrames(context.Context, int, func(Device)) error {
	return errors.New("Npcap 监听需要 Windows")
}
