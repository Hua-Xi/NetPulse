//go:build !windows

package cctvprov

import (
	"context"
	"errors"
)

func OpenRecoveryTool(context.Context) (string, error) {
	return "", errors.New("启动海康官方工具需要 Windows")
}
