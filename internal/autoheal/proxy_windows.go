//go:build windows

package autoheal

import (
	"errors"
	"golang.org/x/sys/windows"

	"runtime"
	"unsafe"
)

// INTERNET_PER_CONN_OPTION_LISTW. Only change the MANUAL bit. ProxyServer,
// ProxyOverride, PAC, autodetection and any other option flags remain intact.
func proxyOptions(expected *uint32, next uint32) (uint32, error) {
	dll := windows.NewLazySystemDLL("wininet.dll")
	query, set := dll.NewProc("InternetQueryOptionW"), dll.NewProc("InternetSetOptionW")
	type opt32 struct{ Code, Lo, Hi uint32 }
	type opt64 struct {
		Code, Pad uint32
		Value     uint64
	}
	type list struct {
		Size         uint32
		Connection   uintptr
		Count, Index uint32
		Options      unsafe.Pointer
	}
	a, b := opt32{Code: 1}, opt64{Code: 1}
	l := list{Count: 1, Options: unsafe.Pointer(&a)}
	wide := unsafe.Sizeof(uintptr(0)) == 8
	if wide {
		l.Options = unsafe.Pointer(&b)
	}
	l.Size = uint32(unsafe.Sizeof(l))
	size := l.Size
	if ok, _, err := query.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(unsafe.Pointer(&size))); ok == 0 {
		return 0, err
	}
	flags := a.Lo
	if wide {
		flags = uint32(b.Value)
	}
	if expected == nil {
		return flags, nil
	}
	if flags != *expected {
		return 0, errors.New("系统代理已由其他程序修改")
	}
	a.Lo, b.Value = next, uint64(next)
	if ok, _, err := set.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(l.Size)); ok == 0 {
		return 0, err
	}
	runtime.KeepAlive(l)
	set.Call(0, 39, 0, 0)
	set.Call(0, 37, 0, 0)
	return next, nil
}
