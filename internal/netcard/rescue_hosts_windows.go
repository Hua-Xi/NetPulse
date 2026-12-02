//go:build windows

package netcard

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"unsafe"
)

func systemHostsPath() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "drivers", "etc", "hosts"), nil
}

var replaceFileW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

func replaceHostsFile(path, staged, backup string) error {
	dest, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	src, err := windows.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	bak, err := windows.UTF16PtrFromString(backup)
	if err != nil {
		return err
	}
	result, _, err := replaceFileW.Call(uintptr(unsafe.Pointer(dest)), uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(bak)), 0, 0, 0)
	if result == 0 {
		return err
	}
	return nil
}
