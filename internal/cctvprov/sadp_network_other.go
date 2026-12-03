// SPDX-License-Identifier: GPL-3.0-only
//go:build !windows || !amd64

package cctvprov

import (
	"context"
	"errors"
)

func ConfigureSADPNetworkSDK(context.Context, int, Device, string, string, Change) error {
	return errors.New("可选海康 SADP SDK 改参需要 Windows x64")
}
