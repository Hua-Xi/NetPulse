//go:build !linux

package rootprobe

import (
	"context"
	"errors"
)

func platformProbe(context.Context, Request) (any, error) {
	return nil, errors.New("当前系统不提供 Android Root 探针")
}
