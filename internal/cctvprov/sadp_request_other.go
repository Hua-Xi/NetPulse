//go:build !windows || !amd64

package cctvprov

import (
	"context"
	"errors"
)

func ReadSADPSDKRequest(ctx context.Context, index int, mac, ip, serial string) (SADPMaterial, error) {
	return SADPMaterial{}, errors.New("海康 Win64 SADP SDK 读取需要 Windows x64")
}
