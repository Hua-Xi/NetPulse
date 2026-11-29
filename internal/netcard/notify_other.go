//go:build !windows

package netcard

import (
	"context"
	"errors"
)

func Notify(context.Context, string, bool, bool) error {
	return errors.New("系统通知仅支持 Windows")
}
