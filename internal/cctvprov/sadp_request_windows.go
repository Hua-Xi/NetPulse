//go:build windows && amd64

package cctvprov

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The V30 callback borrows the SADP_DEVICE_INFO record during the call.
type sadpDevicePrefix struct {
	Series   [12]byte
	Serial   [48]byte
	MAC      [20]byte
	IPv4     [16]byte
	_        [20]byte // Mask and device type
	Port     uint32
	_        [204]byte // Counts, versions, result, model and OEM
	Gateway  [16]byte
	IPv6     [46]byte
	IPv6GW   [46]byte
	IPv6Bits byte
	_        [3]byte
	HTTPPort uint16
}

type sadpEncryptedString struct {
	Length   uint32
	Value    [256]byte
	Reserved [128]byte
}

var _ [440]byte = [unsafe.Sizeof(sadpDevicePrefix{})]byte{}
var _ [436]byte = [unsafe.Offsetof(sadpDevicePrefix{}.HTTPPort)]byte{}
var _ [388]byte = [unsafe.Sizeof(sadpEncryptedString{})]byte{}

// The vendor's search/stop APIs share one process-wide SDK instance.
var sadpSDKMu sync.Mutex
var sadpStopFailed bool
var sadpCallbackMu sync.Mutex
var sadpOnDevice func(*sadpDevicePrefix)
var sadpCallback = windows.NewCallback(func(d *sadpDevicePrefix, _ uintptr) uintptr {
	sadpCallbackMu.Lock()
	defer sadpCallbackMu.Unlock()
	if d != nil && sadpOnDevice != nil {
		sadpOnDevice(d)
	}
	return 0
})

func sadpText(s []byte) string {
	if n := bytes.IndexByte(s, 0); n >= 0 {
		s = s[:n]
	}
	return string(s)
}

func sadpSDKPath() (string, error) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return "", errors.New("读取 Windows 程序目录失败")
	}
	path := filepath.Join(root, "NetPulse", "HikvisionSADP", "Sadp.dll")
	realPath, err := filepath.EvalSymlinks(path)
	if err != nil || !strings.EqualFold(filepath.Clean(realPath), filepath.Clean(path)) {
		return "", fmt.Errorf("请将自备海康官方 Win64 SADP SDK 和配套依赖安装到 %s，或单独选择实验通道", path)
	}
	return path, nil
}

func SADPReceiptSDKAvailable() bool {
	_, err := sadpSDKPath()
	return err == nil
}

func ReadSADPSDKRequest(ctx context.Context, index int, mac, ip, serial string) (SADPMaterial, error) {
	return withSADPSDKDevice(ctx, index, mac, ip, serial, func(dll *windows.DLL, lastError func(string) error) (func() (SADPMaterial, error), error) {
		proc, err := dll.FindProc("SADP_GetDeviceConfig")
		if err != nil {
			return nil, errors.New("海康 SDK 缺少 SADP_GetDeviceConfig")
		}
		return func() (SADPMaterial, error) {
			sn, err := windows.BytePtrFromString(serial)
			if err != nil {
				return SADPMaterial{}, err
			}
			var out sadpEncryptedString
			const getEncryptedString = 2
			ok, _, _ := proc.Call(uintptr(unsafe.Pointer(sn)), getEncryptedString, 0, 0, uintptr(unsafe.Pointer(&out)), unsafe.Sizeof(out))
			if ok == 0 {
				return SADPMaterial{}, lastError("读取设备密码找回请求串")
			}
			return sdkMaterial(out.Value[:], out.Length, ip, serial)
		}, nil
	})
}

func withSADPSDKDevice(ctx context.Context, index int, mac, ip, serial string,
	prepare func(*windows.DLL, func(string) error) (func() (SADPMaterial, error), error), observe ...func(sadpDevicePrefix, SADPObservation)) (SADPMaterial, error) {
	if !sadpSDKMu.TryLock() {
		return SADPMaterial{}, errors.New("另一个海康设备请求正在处理")
	}
	defer sadpSDKMu.Unlock()
	if sadpStopFailed {
		return SADPMaterial{}, errors.New("海康 SDK 上次未能停止，请重新启动 NetPulse")
	}
	path, err := sadpSDKPath()
	if err != nil {
		return SADPMaterial{}, err
	}
	h, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if err != nil {
		return SADPMaterial{}, fmt.Errorf("未能加载 %s，请将海康官方 Win64 SADP SDK 及其配套依赖安装到该目录：%w", path, err)
	}
	dll := windows.DLL{Handle: h}
	defer func() {
		if !sadpStopFailed {
			dll.Release()
		}
	}()
	names := []string{"SADP_Start_V30", "SADP_Stop", "SADP_GetLastError"}
	proc := make(map[string]*windows.Proc, len(names))
	for _, name := range names {
		proc[name], err = dll.FindProc(name)
		if err != nil {
			return SADPMaterial{}, fmt.Errorf("海康 SDK 缺少 %s，请核对官方 Win64 SDK 版本", name)
		}
	}
	// Confirm the interface, exact IP, MAC and full serial before asking for
	// any recovery material. This also handles serials wider than V30's field.
	r, err := InspectSADP(ctx, index, mac, ip)
	if err != nil {
		return SADPMaterial{}, err
	}
	if err = checkRequestSerial(r.Serial, serial); err != nil {
		return SADPMaterial{}, err
	}
	address, _ := net.ParseMAC(mac) // InspectSADP checked this above.
	found := make(chan struct{}, 1)
	var notify sync.Once
	sadpCallbackMu.Lock()
	sadpOnDevice = func(d *sadpDevicePrefix) {
		seenMAC, err := net.ParseMAC(sadpText(d.MAC[:]))
		if err == nil && bytes.Equal(address, seenMAC) && sadpText(d.IPv4[:]) == ip && matchesV30Serial(sadpText(d.Serial[:]), serial) {
			notify.Do(func() {
				for _, note := range observe {
					note(*d, r)
				}
				found <- struct{}{}
			})
		}
	}
	sadpCallbackMu.Unlock()
	defer func() {
		sadpCallbackMu.Lock()
		sadpOnDevice = nil
		sadpCallbackMu.Unlock()
	}()
	// Keep GetLastError on the same native thread as the failing call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	lastError := func(action string) error {
		code, _, _ := proc["SADP_GetLastError"].Call()
		return fmt.Errorf("%s失败（海康 SDK %d），请核对 SDK、驱动、网卡及设备支持的找回方式", action, uint32(code))
	}
	// bInstallNPF=0: a material request must never install a driver.
	start := func() error {
		if ok, _, _ := proc["SADP_Start_V30"].Call(sadpCallback, 0, 0); ok == 0 {
			return lastError("启动设备发现")
		}
		return nil
	}
	stop := func() error {
		if ok, _, _ := proc["SADP_Stop"].Call(); ok == 0 {
			// A callback may still be executing inside this module.
			// Keep it mapped and require a process restart for another query.
			sadpStopFailed = true
			return lastError("停止设备发现")
		}
		return nil
	}
	query, err := prepare(&dll, lastError)
	if err != nil {
		return SADPMaterial{}, err
	}
	return runSADPQuery(ctx, found, start, stop, query)
}
