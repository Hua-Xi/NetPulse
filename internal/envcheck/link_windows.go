//go:build windows

package envcheck

import (
	"errors"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"runtime"
	"syscall"
	"unsafe"
)

func bestInterface() int {
	var idx uint32
	addr := windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: [4]byte{223, 5, 5, 5}}
	proc := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetBestInterfaceEx")
	if proc.Find() != nil {
		return 0
	}
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&addr)), uintptr(unsafe.Pointer(&idx)))
	if r != 0 {
		return 0
	}
	return int(idx)
}
func readWiFi(id string) (WiFi, error) {
	guid, e := windows.GUIDFromString(id)
	if e != nil {
		return WiFi{}, e
	}
	dll := windows.NewLazySystemDLL("wlanapi.dll")
	open := dll.NewProc("WlanOpenHandle")
	if e = open.Find(); e != nil {
		return WiFi{}, e
	}
	var client uintptr
	var version uint32
	r, _, _ := open.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&client)))
	if r != 0 {
		return WiFi{}, syscall.Errno(r)
	}
	defer dll.NewProc("WlanCloseHandle").Call(client, 0)
	var size uint32
	var data unsafe.Pointer
	r, _, _ = dll.NewProc("WlanQueryInterface").Call(client, uintptr(unsafe.Pointer(&guid)), 7, 0, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&data)), 0)
	if r != 0 {
		return WiFi{}, syscall.Errno(r)
	}
	free := dll.NewProc("WlanFreeMemory")
	defer free.Call(uintptr(data))
	if data == nil || size > 1<<20 {
		return WiFi{}, errors.New("WLAN 连接信息无效")
	}
	wifi, bssid, e := connectionInfo(unsafe.Slice((*byte)(data), int(size)))
	if e != nil {
		return WiFi{}, e
	}
	var bss unsafe.Pointer
	// Read the driver's cached BSS list. Do not initiate a radio scan.
	r, _, _ = dll.NewProc("WlanGetNetworkBssList").Call(client, uintptr(unsafe.Pointer(&guid)), 0, 3, 0, 0, uintptr(unsafe.Pointer(&bss)))
	if r == 0 && bss != nil {
		defer free.Call(uintptr(bss))
		total := *(*uint32)(bss)
		if total <= 16<<20 {
			wifi.Band = bandFromBSS(unsafe.Slice((*byte)(bss), int(total)), bssid)
		}
	}
	return wifi, nil
}
func ReadProxy() (ProxyState, error) {
	// INTERNET_PER_CONN_OPTION_LISTW and INTERNET_PER_CONN_OPTIONW. The
	// union's FILETIME member occupies eight bytes on both supported ABIs.
	// A Go trailing zero-sized field adds padding. Use fixed DWORD storage
	// for the union on 64-bit Windows, with a pointer-aligned start.
	type option64 struct {
		Code, Pad uint32
		Value     uint64
	}
	type option32 struct {
		Code  uint32
		Value [2]uint32
	}
	type options struct {
		Size         uint32
		Connection   uintptr
		Count, Index uint32
		Options      unsafe.Pointer
	}
	var opt64 = option64{Code: 1}
	var opt32 = option32{Code: 1}
	list := options{Count: 1, Options: unsafe.Pointer(&opt64)}
	if unsafe.Sizeof(uintptr(0)) == 4 {
		list.Options = unsafe.Pointer(&opt32)
	}
	list.Size = uint32(unsafe.Sizeof(list))
	size := list.Size
	p := windows.NewLazySystemDLL("wininet.dll").NewProc("InternetQueryOptionW")
	if e := p.Find(); e != nil {
		return ProxyState{}, e
	}
	r, _, e := p.Call(0, 75, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(list)
	if r == 0 {
		return ProxyState{}, e
	}
	flags := uint32(opt64.Value)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		flags = opt32.Value[0]
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	saved := false
	address := ""
	if err == nil {
		defer key.Close()
		server, _, _ := key.GetStringValue("ProxyServer")
		saved = server != ""
		address = safeProxyAddress(server)
	}
	v := proxyState(flags, saved)
	v.Address = address
	return v, nil
}
