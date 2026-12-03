//go:build windows && amd64

package cctvprov

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win64 SADP SDK 4.6 Sadp.h. The unused security-question block has the
// layout 4 + 32*(4+4+256+1+127) + 16 + 512, aligned on four bytes.
type sadpResetParamV40 struct {
	Size      uint32
	ResetType byte
	SyncIPC   byte
	Reserved  [2]byte
	Password  [16]byte
	Code      [256]byte
	AuthFile  [260]byte
	GUID      [128]byte
	Questions [13076]byte
	Reserved2 [512]byte
}

type sadpResetReturnV40 struct {
	RetryCount, LockMinutes, RetryValid, LockValid byte
	Reserved                                       [252]byte
}

var _ [14256]byte = [unsafe.Sizeof(sadpResetParamV40{})]byte{}
var _ [280]byte = [unsafe.Offsetof(sadpResetParamV40{}.AuthFile)]byte{}
var _ [256]byte = [unsafe.Sizeof(sadpResetReturnV40{})]byte{}

var sadpKernel = windows.NewLazySystemDLL("kernel32.dll")
var sadpGetACP = sadpKernel.NewProc("GetACP")
var sadpWideCharToMultiByte = sadpKernel.NewProc("WideCharToMultiByte")

func sadpReceiptPath(path string) (string, error) {
	if len(path) < 260 && strings.IndexFunc(path, func(r rune) bool { return r > 127 }) < 0 {
		return path, nil
	}
	wide, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	if name := sadpANSIPath(wide); name != "" {
		return name, nil
	}
	var short [260]uint16
	n, err := windows.GetShortPathName(wide, &short[0], uint32(len(short)))
	if err == nil && n > 0 && n < uint32(len(short)) {
		if name := sadpANSIPath(&short[0]); name != "" {
			return name, nil
		}
	}
	return "", errors.New("SDK 无法表示回执临时路径，请检查 Windows 临时目录")
}

func sadpANSIPath(wide *uint16) string {
	const noBestFit = 0x400
	var flags uintptr = noBestFit
	var substituted uint32
	didSubstitute := &substituted
	page, _, _ := sadpGetACP.Call()
	if page == 65001 {
		// Windows requires both default-character parameters to be null for UTF-8.
		flags, didSubstitute = 0, nil
	}
	var narrow [260]byte
	n, _, _ := sadpWideCharToMultiByte.Call(page, flags, uintptr(unsafe.Pointer(wide)),
		^uintptr(0), uintptr(unsafe.Pointer(&narrow[0])), uintptr(len(narrow)), 0, uintptr(unsafe.Pointer(didSubstitute)))
	runtime.KeepAlive(wide)
	if n <= 1 || n > uintptr(len(narrow)) || substituted != 0 {
		return ""
	}
	return string(narrow[:n-1])
}

func ResetSADPReceiptSDK(ctx context.Context, index int, mac, ip, serial string, data []byte, password string) error {
	if err := CheckSADPReceipt(data, serial); err != nil {
		return err
	}
	if err := validateResetTarget(index, mac, ip, serial, password); err != nil {
		return err
	}
	var issued, accepted bool
	_, err := withSADPSDKDevice(ctx, index, mac, ip, serial, func(dll *windows.DLL, lastError func(string) error) (func() (SADPMaterial, error), error) {
		proc, err := dll.FindProc("SADP_ResetPasswd_V40")
		if err != nil {
			return nil, errors.New("海康 SDK 缺少 SADP_ResetPasswd_V40，请核对官方 Win64 SDK 版本")
		}
		getError, err := dll.FindProc("SADP_GetLastError")
		if err != nil {
			return nil, err
		}
		return func() (SADPMaterial, error) {
			dir, err := os.MkdirTemp("", "NetPulse-SADP-")
			if err != nil {
				return SADPMaterial{}, errors.New("无法创建回执临时目录")
			}
			path := filepath.Join(dir, "Encrypt.xml")
			defer os.Remove(dir)
			defer os.Remove(path)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				return SADPMaterial{}, errors.New("无法写入回执临时文件")
			}
			path, err = sadpReceiptPath(path)
			if err != nil {
				return SADPMaterial{}, err
			}
			sn, err := windows.BytePtrFromString(serial)
			if err != nil {
				return SADPMaterial{}, err
			}
			var in sadpResetParamV40
			in.Size, in.ResetType = uint32(unsafe.Sizeof(in)), 2
			copy(in.Password[:], password)
			copy(in.AuthFile[:], path)
			defer clear(in.Password[:])
			var out sadpResetReturnV40
			if err := ctx.Err(); err != nil {
				return SADPMaterial{}, err
			}
			issued = true
			ok, _, _ := proc.Call(uintptr(unsafe.Pointer(sn)), uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&out)))
			runtime.KeepAlive(sn)
			runtime.KeepAlive(&in)
			runtime.KeepAlive(&out)
			if ok != 0 {
				accepted = true
				return SADPMaterial{}, nil
			}
			code, _, _ := getError.Call()
			switch uint32(code) {
			case 2009, 2018, 2019, 2020, 2022, 2023, 2024:
				return SADPMaterial{}, fmt.Errorf("%w（海康 SDK %d）", ErrSADPResetRejected, uint32(code))
			case 2011, 2015, 2016, 0:
				return SADPMaterial{}, fmt.Errorf("%w（海康 SDK %d）", ErrSADPResetUnconfirmed, uint32(code))
			default:
				return SADPMaterial{}, lastError("提交回执")
			}
		}, nil
	})
	if err != nil && accepted {
		return fmt.Errorf("设备已确认重置，但 SDK 结束时出错：%w", err)
	}
	if err != nil && issued && !errors.Is(err, ErrSADPResetRejected) && !errors.Is(err, ErrSADPResetUnconfirmed) {
		return fmt.Errorf("%w（%v）", ErrSADPResetUnconfirmed, err)
	}
	return err
}
