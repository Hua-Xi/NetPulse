//go:build !windows

// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"errors"
	"golang.org/x/sys/unix"
	"os"
)

func lockLibrary(path string) (func(), error) {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	for {
		e = unix.Flock(int(f.Fd()), unix.LOCK_EX)
		if !errors.Is(e, unix.EINTR) {
			break
		}
	}
	if e != nil {
		f.Close()
		return nil, e
	}
	return func() { f.Close() }, nil
}
