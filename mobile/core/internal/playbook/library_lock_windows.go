//go:build windows

// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"golang.org/x/sys/windows"
	"os"
)

func lockLibrary(path string) (func(), error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	var offset windows.Overlapped
	e = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, &offset)
	if e != nil {
		f.Close()
		return nil, e
	}
	return func() { f.Close() }, nil
}
