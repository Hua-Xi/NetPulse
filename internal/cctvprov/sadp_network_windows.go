// SPDX-License-Identifier: GPL-3.0-only
//go:build windows && amd64

package cctvprov

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SADP SDK 4.6, SADP_DEV_NET_PARAM. Explicit padding preserves Win64 C alignment.
type sadpNetParam struct {
	IPv4, Mask, Gateway [16]byte
	IPv6, IPv6GW        [128]byte
	Port                uint16
	IPv6Bits, DHCP      byte
	HTTPPort            uint16
	_                   [2]byte
	TLSPort             uint32
	Reserved            [122]byte
}

type sadpNetResult struct {
	Retry, LockMinutes byte
	Reserved           [126]byte
}

var _ [440]byte = [unsafe.Sizeof(sadpNetParam{})]byte{}
var _ [312]byte = [unsafe.Offsetof(sadpNetParam{}.TLSPort)]byte{}
var _ [128]byte = [unsafe.Sizeof(sadpNetResult{})]byte{}

func ConfigureSADPNetworkSDK(ctx context.Context, index int, device Device, serial, password string, change Change) error {
	if !SADPReceiptSDKAvailable() {
		return errors.New("未检测到自备的海康 Win64 SADP SDK，请用海康 ISAPI 或厂商工具改参")
	}
	if _, err := Preview([]Device{device}, change, nil); err != nil {
		return err
	}
	if change.StartIP == "" || change.UseDHCP || index <= 0 {
		return errors.New("请选现场网卡并填写新的固定 IPv4 和掩码")
	}
	mac, err := windows.BytePtrFromString(wireMAC(device.MAC))
	if err != nil || wireMAC(device.MAC) == "" {
		return errors.New("请核对所选设备 MAC")
	}
	pass, err := windows.ByteSliceFromString(password)
	if err != nil || len(pass) < 2 || len(pass) > 129 {
		return errors.New("请填写设备现有的管理员密码")
	}
	defer clear(pass)
	done, err := AcquireLogin(ctx, device.IP)
	if err != nil {
		return err
	}
	defer done()

	var current sadpDevicePrefix
	var tlsPort uint32
	var accepted bool
	_, err = withSADPSDKDevice(ctx, index, device.MAC, device.IP, serial,
		func(dll *windows.DLL, lastError func(string) error) (func() (SADPMaterial, error), error) {
			write, err := dll.FindProc("SADP_ModifyDeviceNetParam_V40")
			if err != nil {
				return nil, errors.New("自备 SADP SDK 不支持 SADP_ModifyDeviceNetParam_V40")
			}
			getError, err := dll.FindProc("SADP_GetLastError")
			if err != nil {
				return nil, err
			}
			return func() (SADPMaterial, error) {
				if current.Port > 65535 {
					return SADPMaterial{}, errors.New("设备回报的服务端口无效，未写入")
				}
				param := sadpNetParam{
					Port: uint16(current.Port), HTTPPort: current.HTTPPort,
					IPv6Bits: current.IPv6Bits, TLSPort: tlsPort,
				}
				copy(param.IPv4[:], change.StartIP)
				copy(param.Mask[:], change.Mask)
				copy(param.Gateway[:], change.Gateway)
				copy(param.IPv6[:], sadpText(current.IPv6[:]))
				copy(param.IPv6GW[:], sadpText(current.IPv6GW[:]))
				var result sadpNetResult
				if err := ctx.Err(); err != nil {
					return SADPMaterial{}, err
				}
				ok, _, _ := write.Call(uintptr(unsafe.Pointer(mac)), uintptr(unsafe.Pointer(&pass[0])),
					uintptr(unsafe.Pointer(&param)), uintptr(unsafe.Pointer(&result)), unsafe.Sizeof(result))
				runtime.KeepAlive(mac)
				runtime.KeepAlive(pass)
				runtime.KeepAlive(&param)
				runtime.KeepAlive(&result)
				if ok != 0 {
					accepted = true
					return SADPMaterial{}, nil
				}
				code, _, _ := getError.Call()
				switch code {
				case 2018, 2024:
					return SADPMaterial{}, Trip(device.IP)
				case 2019:
					return SADPMaterial{}, ErrInactiveDevice
				case 0, 2011, 2015, 2016:
					return SADPMaterial{}, fmt.Errorf("结果待核对：未收到明确改参回执（海康 SDK %d），请重新发现设备", code)
				default:
					return SADPMaterial{}, lastError("设置海康固定 IPv4")
				}
			}, nil
		}, func(device sadpDevicePrefix, obs SADPObservation) {
			current, tlsPort = device, obs.sdkTLSPort
		})
	if accepted && err != nil {
		return fmt.Errorf("设备已确认改参，SDK 结束时出错：%w", err)
	}
	return err
}
