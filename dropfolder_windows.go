// SPDX-License-Identifier: GPL-3.0-only
package main

import "golang.org/x/sys/windows"

func openDropFolder(path string) error {
	folder, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, folder, nil, nil, windows.SW_SHOWNORMAL)
}
