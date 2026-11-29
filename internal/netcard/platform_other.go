//go:build !windows

package netcard

import (
	"context"
	"errors"
)

type WindowsExecutor struct{}

func (WindowsExecutor) Inspect(context.Context) (Inventory, error) {
	return Inventory{}, errors.New("网卡管家仅支持 Windows")
}
func (WindowsExecutor) Apply(context.Context, Adapter, Change) error {
	return errors.New("网卡管家仅支持 Windows")
}
func neighborOccupied(int, string) bool { return true }
