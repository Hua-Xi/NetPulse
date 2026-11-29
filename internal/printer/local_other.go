//go:build !windows

package printer

import (
	"context"
	"errors"
)

func local(ctx context.Context, r *Report) error {
	return errors.New("本机打印取证需要 Windows")
}
func repairLocal(ctx context.Context, q RepairRequest) error {
	return errors.New("打印队列修复需要 Windows")
}
