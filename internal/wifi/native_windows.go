package wifi

import (
	"context"
	"errors"
	"golang.org/x/sys/windows"
	"net"
	"strings"
	"time"
	"unsafe"
)

var dll = windows.NewLazySystemDLL("wlanapi.dll")
var openHandle = dll.NewProc("WlanOpenHandle")
var closeHandle = dll.NewProc("WlanCloseHandle")
var enumInterfaces = dll.NewProc("WlanEnumInterfaces")
var scan = dll.NewProc("WlanScan")
var getBSS = dll.NewProc("WlanGetNetworkBssList")
var query = dll.NewProc("WlanQueryInterface")
var freeMemory = dll.NewProc("WlanFreeMemory")

type ssid struct {
	Length uint32
	Bytes  [32]byte
}

func (s ssid) name() string { return strings.ToValidUTF8(string(s.Bytes[:min(s.Length, 32)]), "�") }

type adapter struct {
	ID          windows.GUID
	Description [256]uint16
	State       uint32
}
type interfaceList struct {
	Count, Index uint32
	First        adapter
}
type rateSet struct {
	Length uint32
	Rates  [126]uint16
}
type bssEntry struct {
	SSID                     ssid
	PhyID                    uint32
	MAC                      [6]byte
	BSSType, PhyType         uint32
	RSSI                     int32
	Quality                  uint32
	InRegDomain              uint8
	Beacon                   uint16
	_                        uint32 // Preserve the Windows ULONGLONG alignment on 32-bit Go, too.
	Timestamp, HostTimestamp uint64
	Capability               uint16
	Frequency                uint32
	Rates                    rateSet
	IEOffset, IESize         uint32
}
type bssList struct {
	Size, Count uint32
	First       bssEntry
}
type association struct {
	SSID                               ssid
	BSSType                            uint32
	MAC                                [6]byte
	PhyType, PhyIndex, Quality, Rx, Tx uint32
}
type security struct{ Enabled, OneX, Auth, Cipher uint32 }
type attributes struct {
	State, Mode uint32
	Profile     [256]uint16
	Link        association
	Security    security
}

func checked(code uintptr) error {
	if code == 0 {
		return nil
	}
	return windows.Errno(code)
}
func unavailable(err error) bool {
	return errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) || errors.Is(err, windows.ERROR_MOD_NOT_FOUND)
}
func connect() (uintptr, []adapter, error) {
	if err := openHandle.Find(); err != nil {
		return 0, nil, err
	}
	var h uintptr
	var version uint32
	c, _, _ := openHandle.Call(2, 0, uintptr(unsafe.Pointer(&version)), uintptr(unsafe.Pointer(&h)))
	if e := checked(c); e != nil {
		return 0, nil, e
	}
	var list *interfaceList
	c, _, _ = enumInterfaces.Call(h, 0, uintptr(unsafe.Pointer(&list)))
	if e := checked(c); e != nil {
		closeHandle.Call(h, 0)
		return 0, nil, e
	}
	if list == nil || list.Count > 1024 {
		if list != nil {
			freeMemory.Call(uintptr(unsafe.Pointer(list)))
		}
		closeHandle.Call(h, 0)
		return 0, nil, errors.New("Windows 返回了无效的网卡列表")
	}
	defer freeMemory.Call(uintptr(unsafe.Pointer(list)))
	return h, append([]adapter(nil), unsafe.Slice(&list.First, list.Count)...), nil
}
func readBSS(h uintptr, a *adapter) ([]AP, error) {
	var list *bssList
	c, _, _ := getBSS.Call(h, uintptr(unsafe.Pointer(&a.ID)), 0, 3, 0, 0, uintptr(unsafe.Pointer(&list)))
	if e := checked(c); e != nil {
		return nil, e
	}
	if list == nil {
		return nil, errors.New("无线驱动返回空列表")
	}
	defer freeMemory.Call(uintptr(unsafe.Pointer(list)))
	if list.Size < 8 || list.Size > 128<<20 || uint64(list.Count)*uint64(unsafe.Sizeof(bssEntry{}))+8 > uint64(list.Size) {
		return nil, errors.New("无线驱动返回的扫描数据长度异常")
	}
	aps := []AP{}
	for _, v := range unsafe.Slice(&list.First, list.Count) {
		band, ch := frequency(v.Frequency)
		aps = append(aps, AP{SSID: v.SSID.name(), BSSID: net.HardwareAddr(v.MAC[:]).String(), Band: band, Channel: ch, Interface: windows.UTF16ToString(a.Description[:]), RSSI: int(v.RSSI), Quality: int(min(100, v.Quality))})
	}
	return aps, nil
}
func degraded(r *Report, e error) bool {
	switch {
	case errors.Is(e, windows.ERROR_ACCESS_DENIED):
		r.LocationDenied = true
		r.Note = locationNote
		return true
	case unavailable(e):
		r.Note = "Windows 无线服务不可用，请确认有无线网卡并开启 WLAN AutoConfig 服务。"
		return true
	}
	return false
}
func scanNative(ctx context.Context) (Report, error) {
	r := Report{APs: []AP{}, Channels: []Channel{}}
	if e := ctx.Err(); e != nil {
		return r, e
	}
	h, ads, e := connect()
	if e != nil {
		if degraded(&r, e) {
			return r, nil
		}
		r.Note = "无法读取无线网卡。请检查 Wi-Fi 开关、无线驱动与 Windows 位置权限。"
		return r, nil
	}
	defer closeHandle.Call(h, 0)
	if len(ads) == 0 {
		r.Note = "没有找到无线网卡，请接入或启用无线网卡后再扫。"
		return r, nil
	}
	var active []adapter
	missed := false
	for _, a := range ads {
		if err := ctx.Err(); err != nil {
			return r, err
		}
		if a.State == 0 { // wlan_interface_state_not_ready
			missed = true
			continue
		}
		c, _, _ := scan.Call(h, uintptr(unsafe.Pointer(&a.ID)), 0, 0, 0)
		if e := checked(c); e != nil {
			if degraded(&r, e) {
				return r, nil
			}
			missed = true
			continue
		}
		active = append(active, a)
	}
	if len(active) > 0 {
		timer := time.NewTimer(4 * time.Second)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return r, ctx.Err()
		case <-timer.C:
		}
	}
	for i := range active {
		if e := ctx.Err(); e != nil {
			return r, e
		}
		aps, e := readBSS(h, &active[i])
		if e != nil {
			if degraded(&r, e) {
				return r, nil
			}
			missed = true
			continue
		}
		r.APs = append(r.APs, aps...)
	}
	r.Note = "按驱动最近一次扫描估算拥挤度，选信道还需核对 AP 支持的地区、带宽和 DFS 设置。"
	if len(r.APs) == 0 && missed {
		r.Note = "无线网卡尚未就绪。请开启 Wi-Fi、关闭飞行模式，并检查「Windows 设置 → 隐私和安全性 → 位置」的权限。"
	} else if len(r.APs) == 0 {
		r.Note = "未看到附近 Wi-Fi。请确认无线功能已打开，再靠近接入点重试。"
	} else if missed {
		r.Note += " 部分无线网卡未就绪，当前仅显示已读取的结果。"
	}
	summarize(&r)
	return r, nil
}
func Current(ctx context.Context) (Connection, error) {
	var v Connection
	if e := ctx.Err(); e != nil {
		return v, e
	}
	h, ads, e := connect()
	if e != nil {
		var r Report
		if degraded(&r, e) {
			v.Note, v.LocationDenied = r.Note, r.LocationDenied
			return v, nil
		}
		return v, e
	}
	defer closeHandle.Call(h, 0)
	for _, a := range ads {
		if a.State != 1 {
			continue
		}
		var n uint32
		var data *attributes
		c, _, _ := query.Call(h, uintptr(unsafe.Pointer(&a.ID)), 7, 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&data)), 0)
		if e := checked(c); e != nil {
			var r Report
			if degraded(&r, e) {
				v.Note, v.LocationDenied = r.Note, r.LocationDenied
				return v, nil
			}
			if errors.Is(e, windows.ERROR_INVALID_STATE) {
				continue
			}
			return v, e
		}
		if data == nil {
			return v, errors.New("没有读到无线连接详情")
		}
		defer freeMemory.Call(uintptr(unsafe.Pointer(data)))
		if uintptr(n) < unsafe.Sizeof(attributes{}) {
			return v, errors.New("无线连接详情不完整")
		}
		if data.State != 1 {
			continue
		}
		return Connection{SSID: data.Link.SSID.name(), BSSID: net.HardwareAddr(data.Link.MAC[:]).String(), Quality: int(min(100, data.Link.Quality)), Interface: windows.UTF16ToString(a.Description[:]), Connected: true}, nil
	}
	v.Note = "当前未连接 Wi-Fi"
	return v, nil
}
