//go:build !windows || !amd64

package cctvprov

import (
	"context"
	"errors"
)

func SADPReceiptSDKAvailable() bool { return false }

func ResetSADPReceiptSDK(context.Context, int, string, string, string, []byte, string) error {
	return errors.New("官方 SADP SDK 回执通道需要 Windows x64，可单独选择实验通道")
}
