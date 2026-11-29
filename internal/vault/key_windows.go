package vault

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

func crypt(value []byte, decode bool) ([]byte, error) {
	if len(value) == 0 {
		return nil, windows.ERROR_INVALID_DATA
	}
	in := windows.DataBlob{Size: uint32(len(value)), Data: &value[0]}
	var out windows.DataBlob
	var err error
	if decode {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	result := unsafe.Slice(out.Data, out.Size)
	copyOfResult := append([]byte(nil), result...)
	clear(result)
	return copyOfResult, nil
}
func Seal(v []byte) ([]byte, error) { return crypt(v, false) }
func Open(v []byte) ([]byte, error) { return crypt(v, true) }
