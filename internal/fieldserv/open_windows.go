package fieldserv

import (
	"golang.org/x/sys/windows"
	"os"
	"strings"
	"unsafe"
)

// Resolve the entire relative name against the pinned directory handle. The
// kernel rejects reparse points during lookup, including intermediate junctions.
func (r *root) open(name string) (*os.File, error) {
	p, e := parts(name)
	if e != nil {
		return nil, e
	}
	relative, e := windows.NewNTUnicodeString(strings.Join(p, "\\"))
	if e != nil {
		return nil, denied
	}
	a := windows.OBJECT_ATTRIBUTES{RootDirectory: windows.Handle(r.dir.Fd()), ObjectName: relative, Attributes: windows.OBJ_DONT_REPARSE | windows.OBJ_CASE_INSENSITIVE}
	a.Length = uint32(unsafe.Sizeof(a))
	var h windows.Handle
	var result windows.IO_STATUS_BLOCK
	e = windows.NtCreateFile(&h, windows.FILE_GENERIC_READ, &a, &result, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.FILE_OPEN, windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if e != nil {
		return nil, denied
	}
	return os.NewFile(uintptr(h), name), nil
}
