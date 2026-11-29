//go:build windows

package discovery

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

func dllPath() string {
	root, e := windows.GetSystemDirectory()
	if e != nil {
		return ""
	}
	return filepath.Join(root, "Npcap", "wpcap.dll")
}
func PassiveAvailable() bool {
	p := dllPath()
	f, e := os.Stat(p)
	return e == nil && f.Mode().IsRegular()
}
func listenFrames(ctx context.Context, index int, record func(Device)) error {
	return capture(ctx, index, false, false, 2048, nil, func(b []byte, _ int, _ time.Time) {
		if d, ok := Frame(b); ok {
			record(d)
		}
	})
}

// CaptureRadar observes the selected Ethernet interface and optionally sends one DHCP discovery frame.
func CaptureRadar(ctx context.Context, index int, discover []byte, record func([]byte)) error {
	return capture(ctx, index, true, false, 2048, discover, func(b []byte, _ int, _ time.Time) { record(b) })
}
func CaptureTraffic(ctx context.Context, index int, record func([]byte, int)) error {
	return capture(ctx, index, true, true, 2048, nil, func(b []byte, n int, _ time.Time) { record(b, n) })
}

// CapturePackets uses the Npcap frame timestamp and the original wire length.
func CapturePackets(ctx context.Context, index int, record func([]byte, int, time.Time)) error {
	if !PassiveAvailable() {
		return errors.New("未检测到 Npcap，无法启动本机抓包。请安装 Npcap 并确认捕获权限。")
	}
	return capture(ctx, index, false, true, 65535, nil, record)
}
func capture(ctx context.Context, index int, radar, all bool, snaplen uint32, discover []byte, record func([]byte, int, time.Time)) error {
	path := dllPath()
	if path == "" || !PassiveAvailable() {
		return errors.New("未安装 Npcap，已保留 UDP 发现")
	}
	h, e := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
	if e != nil {
		return e
	}
	dll := windows.DLL{Handle: h}
	defer dll.Release()
	procs := map[string]*windows.Proc{}
	for _, n := range []string{"pcap_open_live", "pcap_close", "pcap_datalink", "pcap_compile", "pcap_setfilter", "pcap_freecode", "pcap_setnonblock", "pcap_next_ex"} {
		p, e := dll.FindProc(n)
		if e != nil {
			return e
		}
		procs[n] = p
	}
	iphlp := windows.NewLazySystemDLL("iphlpapi.dll")
	var luid uint64
	var guid windows.GUID
	a, _, _ := iphlp.NewProc("ConvertInterfaceIndexToLuid").Call(uintptr(index), uintptr(unsafe.Pointer(&luid)))
	if a != 0 {
		return fmt.Errorf("网卡索引无效 %d", a)
	}
	a, _, _ = iphlp.NewProc("ConvertInterfaceLuidToGuid").Call(uintptr(unsafe.Pointer(&luid)), uintptr(unsafe.Pointer(&guid)))
	if a != 0 {
		return errors.New("读取网卡 GUID 失败")
	}
	name, _ := windows.BytePtrFromString(`\Device\NPF_` + guid.String())
	var errbuf [256]byte
	var promisc uintptr
	if radar {
		promisc = 1
	}
	handle, _, _ := procs["pcap_open_live"].Call(uintptr(unsafe.Pointer(name)), uintptr(snaplen), promisc, 50, uintptr(unsafe.Pointer(&errbuf[0])))
	if handle == 0 {
		return errors.New("无法打开 Npcap 网卡，请检查驱动状态和用户捕获权限")
	}
	defer procs["pcap_close"].Call(handle)
	link, _, _ := procs["pcap_datalink"].Call(handle)
	if link != 1 {
		return errors.New("仅支持以太网链路类型")
	}
	var program struct {
		N     uint32
		Insns *byte
	}
	// Fixed link metadata only; no promiscuous mode, packet files or injected filters.
	expr := "arp or ether proto 0x88cc or ether dst 01:00:0c:cc:cc:cc or (ether broadcast and ip) or (vlan and (arp or ether proto 0x88cc or (ether broadcast and ip)))"
	if radar {
		expr = "ether multicast or ip or ip6 or vlan"
	}
	if all {
		expr = "len >= 14"
	}
	filter, _ := windows.BytePtrFromString(expr)
	ret, _, _ := procs["pcap_compile"].Call(handle, uintptr(unsafe.Pointer(&program)), uintptr(unsafe.Pointer(filter)), 1, 0xffffffff)
	if int32(ret) != 0 {
		return errors.New("无法编译链路元数据过滤器")
	}
	defer procs["pcap_freecode"].Call(uintptr(unsafe.Pointer(&program)))
	ret, _, _ = procs["pcap_setfilter"].Call(handle, uintptr(unsafe.Pointer(&program)))
	if int32(ret) != 0 {
		return errors.New("无法安装链路过滤器")
	}
	ret, _, _ = procs["pcap_setnonblock"].Call(handle, 1, uintptr(unsafe.Pointer(&errbuf[0])))
	if int32(ret) != 0 {
		return errors.New("驱动不支持可取消的非阻塞监听")
	}
	if len(discover) > 0 {
		send, err := dll.FindProc("pcap_sendpacket")
		if err != nil {
			return errors.New("驱动不支持 DHCP Discover")
		}
		rc, _, _ := send.Call(handle, uintptr(unsafe.Pointer(&discover[0])), uintptr(len(discover)))
		if int32(rc) != 0 {
			return errors.New("发送 DHCP Discover 失败")
		}
	}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	type header struct {
		Sec, Usec   int32
		Cap, Length uint32
	}
	for ctx.Err() == nil {
		var hdr *header
		var data *byte
		ret, _, _ = procs["pcap_next_ex"].Call(handle, uintptr(unsafe.Pointer(&hdr)), uintptr(unsafe.Pointer(&data)))
		switch int32(ret) {
		case 1:
			if hdr != nil && data != nil && hdr.Cap <= snaplen && hdr.Cap <= hdr.Length {
				record(unsafe.Slice(data, int(hdr.Cap)), int(hdr.Length), time.Unix(int64(hdr.Sec), int64(hdr.Usec)*1000))
			}
		case 0:
			select {
			case <-tick.C:
			case <-ctx.Done():
			}
		default:
			return errors.New("驱动停止返回帧")
		}
	}
	return nil
}
