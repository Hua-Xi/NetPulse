//go:build !windows

// SPDX-License-Identifier: GPL-3.0-only
package main

import "errors"

func openDropFolder(string) error {
	return errors.New("请在 Windows 桌面版中打开接收文件夹")
}
