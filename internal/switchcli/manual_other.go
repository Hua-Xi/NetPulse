//go:build !windows

package switchcli

import (
	"errors"
	"io/fs"
)

func linked(fi fs.FileInfo) bool { return fi.Mode()&fs.ModeSymlink != 0 }
func launchManual(string) error  { return errors.New("请在 Windows 桌面端打开手册") }
