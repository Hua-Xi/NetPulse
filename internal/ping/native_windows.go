//go:build windows

package ping

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"netpulse/internal/probeclock"
)

var (
	iphlpapi    = syscall.NewLazyDLL("iphlpapi.dll")
	icmpCreate  = iphlpapi.NewProc("IcmpCreateFile")
	icmp6Create = iphlpapi.NewProc("Icmp6CreateFile")
	icmpClose   = iphlpapi.NewProc("IcmpCloseHandle")
	icmpSend    = iphlpapi.NewProc("IcmpSendEcho2Ex")
	icmp6Send   = iphlpapi.NewProc("Icmp6SendEcho2")
)

// These byte arrays model the documented wire-facing ABI, not pointer-sized Go
// structs. IP_OPTION_INFORMATION32 is 8 bytes on Win64. Echo reply status and RTT
// are at offsets 4/8 for IPv4; ICMPV6_ECHO_REPLY has a packed 26-byte address,
// 2 bytes padding, status at 28 and RTT at 32. No returned data pointer is read.
// Microsoft SDK IPExport.h brackets IPV6_ADDRESS_EX with pshpack1/poppack:
// https://github.com/microsoft/win32metadata/blob/main/generation/WinSDK/RecompiledIdlHeaders/um/IPExport.h
// Its packed scope ID is at offset 22, independently of the outer padding.
// Microsoft's generated windows-rs binding confirms repr(C, packed(1)):
// https://github.com/microsoft/windows-rs/blob/master/crates/libs/windows/src/Windows/Win32/NetworkManagement/IpHelper/mod.rs
const optionSize = 8
const echoReplySize = 28
const echo6ReplySize = 36

func nativeProbe(ctx context.Context, c Config, s Sample) Sample {
	destination, err := net.ResolveIPAddr("ip", c.Address)
	if err != nil {
		s.Error = err.Error()
		return s
	}
	v6 := destination.IP.To4() == nil
	if c.Source != "" {
		source, e := net.ResolveIPAddr("ip", c.Source)
		if e != nil || (source.IP.To4() == nil) != v6 {
			s.Error = "目标与源地址的 IP 协议版本不匹配"
			return s
		}
	}
	create, send := icmpCreate, icmpSend
	if v6 {
		create, send = icmp6Create, icmp6Send
	}
	for _, p := range []*syscall.LazyProc{create, send, icmpClose} {
		if e := p.Find(); e != nil {
			s.Error = "Windows ICMP 组件不可用：" + e.Error()
			return s
		}
	}
	handle, _, callErr := create.Call()
	if handle == 0 || handle == ^uintptr(0) {
		s.Error = "无法打开 Windows ICMP 句柄：" + callErr.Error()
		return s
	}
	defer icmpClose.Call(handle)
	payload := make([]byte, c.Size)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	options := [optionSize]byte{byte(c.TTL), byte(c.TOS), 0, 0, 0, 0, 0, 0}
	if c.DF {
		options[2] = 0x02
	}
	buffer := make([]byte, c.Size+128)
	timeout := time.Duration(c.TimeoutMS) * time.Millisecond
	if deadline, ok := ctx.Deadline(); ok {
		if left := time.Until(deadline); left < timeout {
			timeout = left
		}
	}
	if timeout <= 0 {
		s.Status = "cancelled"
		s.Error = "任务已停止"
		return s
	}
	timeoutMS := uintptr((timeout + time.Millisecond - 1) / time.Millisecond)
	var replies uintptr
	start := probeclock.Now()
	if v6 {
		dst, e := sockaddr6(destination)
		if e != nil {
			s.Error = e.Error()
			return s
		}
		source := &net.IPAddr{IP: net.IPv6zero}
		if c.Source != "" {
			source, _ = net.ResolveIPAddr("ip", c.Source)
		}
		src, e := sockaddr6(source)
		if e != nil {
			s.Error = e.Error()
			return s
		}
		replies, _, callErr = send.Call(handle, 0, 0, 0, uintptr(unsafe.Pointer(&src[0])), uintptr(unsafe.Pointer(&dst[0])), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), uintptr(unsafe.Pointer(&options[0])), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeoutMS)
		runtime.KeepAlive(src)
		runtime.KeepAlive(dst)
	} else {
		var src uint32
		if c.Source != "" {
			source, _ := net.ResolveIPAddr("ip", c.Source)
			src = binary.LittleEndian.Uint32(source.IP.To4())
		}
		dst := binary.LittleEndian.Uint32(destination.IP.To4())
		replies, _, callErr = send.Call(handle, 0, 0, 0, uintptr(src), uintptr(dst), uintptr(unsafe.Pointer(&payload[0])), uintptr(len(payload)), uintptr(unsafe.Pointer(&options[0])), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), timeoutMS)
	}
	runtime.KeepAlive(payload)
	runtime.KeepAlive(options)
	runtime.KeepAlive(buffer)
	s.RTTMs = preciseMS(probeclock.Since(start))
	s.TotalMs = s.RTTMs
	if ctx.Err() == context.Canceled {
		s.Status = "cancelled"
		s.Error = "任务已停止"
		return s
	}
	if replies == 0 {
		if code, ok := callErr.(syscall.Errno); ok {
			s.Code = uint32(code)
		}
		s.Status, s.Error = statusText(s.Code)
		if s.Code == 0 {
			s.Status = "error"
			s.Error = "Windows 未返回 ICMP 结果"
		}
		return s
	}
	if v6 {
		address, code, err := parseEcho6Reply(buffer)
		if err != nil {
			s.Error = err.Error()
			return s
		}
		s.Address, s.Code = address, code
	} else {
		s.Code = binary.LittleEndian.Uint32(buffer[4:8])
		s.Address = net.IP(buffer[:4]).String()
	}
	s.Responded = true
	s.Status, s.Error = statusText(s.Code)
	return s
}

func parseEcho6Reply(buffer []byte) (string, uint32, error) {
	if len(buffer) < echo6ReplySize {
		return "", 0, fmt.Errorf("IPv6 ICMP 响应结构不完整")
	}
	address := net.IP(buffer[6:22]).String()
	if scope := binary.LittleEndian.Uint32(buffer[22:26]); scope != 0 {
		address += "%" + strconv.FormatUint(uint64(scope), 10)
	}
	return address, binary.LittleEndian.Uint32(buffer[28:32]), nil
}

func sockaddr6(address *net.IPAddr) ([28]byte, error) {
	var b [28]byte
	binary.LittleEndian.PutUint16(b[:2], 23) // Windows AF_INET6.
	if address == nil || address.IP.To16() == nil {
		return b, fmt.Errorf("无效 IPv6 地址")
	}
	copy(b[8:24], address.IP.To16())
	if address.Zone != "" {
		index, e := strconv.Atoi(address.Zone)
		if e != nil {
			iface, err := net.InterfaceByName(address.Zone)
			if err != nil {
				return b, fmt.Errorf("IPv6 区域编号无效：%w", err)
			}
			index = iface.Index
		}
		if index < 0 || uint64(index) > uint64(^uint32(0)) {
			return b, fmt.Errorf("IPv6 区域编号超出有效范围")
		}
		binary.LittleEndian.PutUint32(b[24:28], uint32(index))
	}
	return b, nil
}

func statusText(code uint32) (string, string) {
	switch code {
	case 0:
		return "success", ""
	case 11010, 1460:
		return "timeout", "超时未收到响应；设备可能禁用了 ICMP，请结合 TCP/HTTP 和终点丢包判断"
	case 11013, 11014, 11041:
		return "ttl_expired", "TTL/Hop Limit 已耗尽；这是路由追踪中间节点的正常响应"
	case 11009:
		return "packet_too_big", "报文过大，路径要求分片；可减小载荷或检查 MTU（IPv4 IP/ICMP 头通常另占 28 字节）"
	case 11002, 11003, 11004, 11005, 11040, 11045:
		return "unreachable", "目标或路由不可达，请检查网关、地址、路由和防火墙"
	case 5:
		return "error", "Windows 拒绝访问；请检查本机安全策略，基础 ICMP 通常无需管理员权限"
	default:
		return "error", fmt.Sprintf("Windows ICMP 错误 %d；请检查源 IP 是否属于本机、网卡状态和路由", code)
	}
}
