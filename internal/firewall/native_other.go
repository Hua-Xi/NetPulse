//go:build !windows

package firewall

import (
	"context"
	"errors"
)

func inspect(context.Context, bool) (policy, error) {
	return policy{}, errors.New("此项检查需要 Windows Defender 防火墙")
}
