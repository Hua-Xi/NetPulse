//go:build !linux

// SPDX-License-Identifier: GPL-3.0-only
package rootprobe

import (
	"errors"
	"net/netip"
)

var errAliasUnsupported = errors.New("当前系统不支持临时辅助地址")

func aliasInterfaces() ([]aliasInterface, error) { return nil, errAliasUnsupported }
func changeAlias(int, netip.Prefix, bool) error  { return errAliasUnsupported }
