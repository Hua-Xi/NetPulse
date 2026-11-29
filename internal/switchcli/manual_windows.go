package switchcli

import (
	"golang.org/x/sys/windows"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
)

func linked(fi fs.FileInfo) bool {
	a, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return !ok || a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
func launchManual(p string) error {
	// Pin each component against replacement while ShellExecute resolves the file.
	if strings.HasPrefix(p, `\\`) {
		return unsafeManual
	}
	var handles []windows.Handle
	defer func() {
		for _, h := range handles {
			windows.CloseHandle(h)
		}
	}()
	var chain []string
	for cur := p; ; cur = filepath.Dir(cur) {
		chain = append(chain, cur)
		if filepath.Dir(cur) == cur {
			break
		}
	}
	for i := len(chain) - 1; i >= 0; i-- {
		ptr, e := windows.UTF16PtrFromString(chain[i])
		if e != nil {
			return e
		}
		h, e := windows.CreateFile(ptr, windows.FILE_READ_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
		if e != nil {
			return e
		}
		handles = append(handles, h)
		var info windows.ByHandleFileInformation
		if e = windows.GetFileInformationByHandle(h, &info); e != nil {
			return e
		}
		if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return unsafeManual
		}
	}
	file, _ := windows.UTF16PtrFromString(p)
	verb, _ := windows.UTF16PtrFromString("open")
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}
