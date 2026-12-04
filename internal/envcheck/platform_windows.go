//go:build windows

package envcheck

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func inspectPlatform() platformInfo {
	p := platformInfo{admin: windows.GetCurrentProcessToken().IsElevated(), checks: []CheckResult{}}
	if p.admin {
		p.checks = append(p.checks, CheckResult{"当前权限", "ok", "当前进程已提升权限；基础探测无需管理员权限"})
	} else {
		p.checks = append(p.checks, CheckResult{"当前权限", "ok", "普通用户模式；Ping / MTR / TCP / HTTP 可用，无需提权"})
	}
	dll := windows.NewLazySystemDLL("iphlpapi.dll")
	p.icmp = dll.NewProc("IcmpSendEcho2Ex").Find() == nil && dll.NewProc("Icmp6SendEcho2").Find() == nil
	if p.icmp {
		p.checks = append(p.checks, CheckResult{"Windows ICMP API", "ok", "已发现原生 IPv4 / IPv6 ICMP 接口；实际连通性由探测结果判断"})
	} else {
		p.checks = append(p.checks, CheckResult{"Windows ICMP API", "warn", "未找到完整 ICMP 接口；可继续使用 TCP / HTTP 探测"})
	}
	if version := webViewVersion(); version != "" {
		p.checks = append(p.checks, CheckResult{"WebView2", "ok", "检测到 Evergreen Runtime 注册版本 " + version})
	} else {
		p.checks = append(p.checks, CheckResult{"WebView2", "warn", "未检测到 Evergreen Runtime 注册信息；桌面界面需安装 WebView2 Runtime，CLI 不受影响"})
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	driver := filepath.Join(root, "System32", "drivers", "npcap.sys")
	dllPath := filepath.Join(root, "System32", "Npcap", "wpcap.dll")
	_, driverErr := os.Stat(driver)
	_, dllErr := os.Stat(dllPath)
	if driverErr == nil && dllErr == nil {
		p.checks = append(p.checks, CheckResult{"Npcap（可选）", "info", "已安装 Npcap，打开抓包页可检查驱动是否可用"})
	} else {
		p.checks = append(p.checks, CheckResult{"Npcap（可选）", "info", "未装 Npcap（不影响 Ping 和扫网段；装约 1 MB 的官方驱动后可抓包、查环路）"})
	}
	return p
}

func enrichInterfaces(items []Adapter) error {
	var size uint32 = 15000
	var buffer []byte
	for attempts := 0; attempts < 3; attempts++ {
		if size == 0 || size > 4*1024*1024 {
			return errors.New("网卡信息缓冲区大小异常")
		}
		buffer = make([]byte, size)
		head := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buffer[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, 0x80, 0, head, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue
		}
		if err != nil {
			return err
		}
		for a := head; a != nil; a = a.Next {
			for i := range items {
				if a.IfIndex != 0 && uint32(items[i].Index) != a.IfIndex ||
					a.IfIndex == 0 && uint32(items[i].Index) != a.Ipv6IfIndex {
					continue
				}
				items[i].Wireless = a.IfType == 71 // IF_TYPE_IEEE80211
				items[i].guid = windows.BytePtrToString(a.AdapterName)
				items[i].description = windows.UTF16PtrToString(a.Description)
				items[i].physical = IsPhysicalInterface(items[i].Index)
				for dns := a.FirstDnsServerAddress; dns != nil; dns = dns.Next {
					if dns.Address.Sockaddr != nil {
						if ip := dns.Address.IP(); ip != nil && !ip.IsUnspecified() {
							items[i].DNS = append(items[i].DNS, ip.String())
						}
					}
				}
				if a.TransmitLinkSpeed != ^uint64(0) {
					items[i].LinkSpeedMbps = float64(a.TransmitLinkSpeed) / 1e6
				}
				if a.ReceiveLinkSpeed != ^uint64(0) {
					items[i].ReceiveSpeedMbps = float64(a.ReceiveLinkSpeed) / 1e6
				}
				for gateway := a.FirstGatewayAddress; gateway != nil; gateway = gateway.Next {
					if gateway.Address.Sockaddr == nil {
						continue
					}
					if ip := gateway.Address.IP(); ip != nil && !ip.IsUnspecified() {
						items[i].Gateways = append(items[i].Gateways, ip.String())
					}
				}
			}
		}
		runtime.KeepAlive(buffer)
		return nil
	}
	return errors.New("读取期间网卡发生变化，请刷新环境体检")
}

// ARP returns the current local IPv4 neighbor cache. It never sends ARP packets
// and cannot discover MAC addresses across a router. The OS call is synchronous
// and local; cancellation is checked immediately before and after it.
func ARP(ctx context.Context) (map[string]string, error) { return ARPForInterface(ctx, 0) }
func ARPForInterface(ctx context.Context, index int) (map[string]string, error) {
	result := map[string]string{}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	proc := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetIpNetTable")
	if err := proc.Find(); err != nil {
		return result, err
	}
	var size uint32
	code, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	if code == 232 {
		return result, nil
	} // ERROR_NO_DATA
	if code != 122 && code != 0 {
		return result, syscall.Errno(code)
	}
	for attempts := 0; attempts < 3; attempts++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if size < 4 || size > 4*1024*1024 {
			return result, errors.New("ARP 表大小异常")
		}
		buffer := make([]byte, size)
		code, _, _ = proc.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(unsafe.Pointer(&size)), 0)
		if code == 122 {
			continue
		}
		if code == 232 {
			return result, nil
		}
		if code != 0 {
			return result, syscall.Errno(code)
		}
		if err := ctx.Err(); err != nil {
			return result, err
		}
		parsed, err := parseARPForInterface(buffer, index)
		runtime.KeepAlive(buffer)
		return parsed, err
	}
	return result, errors.New("ARP 表变化过快，请稍后重试")
}

func parseARP(buffer []byte) (map[string]string, error) { return parseARPForInterface(buffer, 0) }
func parseARPForInterface(buffer []byte, index int) (map[string]string, error) {
	result := map[string]string{}
	if len(buffer) < 4 {
		return result, errors.New("ARP 表头不完整")
	}
	count := int(binary.LittleEndian.Uint32(buffer[:4]))
	// MIB_IPNETROW contains only DWORDs and an 8-byte MAC array: 24 bytes,
	// alignment 4 on both Windows 32 and 64-bit ABIs.
	if count > (len(buffer)-4)/24 {
		return result, errors.New("ARP 表长度不完整")
	}
	for i := 0; i < count; i++ {
		row := buffer[4+i*24 : 4+(i+1)*24]
		if index != 0 && binary.LittleEndian.Uint32(row[:4]) != uint32(index) {
			continue
		}
		length := binary.LittleEndian.Uint32(row[4:8])
		kind := binary.LittleEndian.Uint32(row[20:24])
		if length != 6 || (kind != 3 && kind != 4) {
			continue
		}
		ip := net.IPv4(row[16], row[17], row[18], row[19]).String()
		mac := net.HardwareAddr(row[8:14]).String()
		if mac != "00:00:00:00:00:00" && mac != "ff:ff:ff:ff:ff:ff" {
			result[ip] = mac
		}
	}
	return result, nil
}

// Registry locations are specified by Microsoft WebView2 distribution docs:
// https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution
func webViewVersion() string {
	const client = `SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		for _, view := range []uint32{registry.WOW64_32KEY, registry.WOW64_64KEY} {
			key, err := registry.OpenKey(root, client, registry.QUERY_VALUE|view)
			if err != nil {
				continue
			}
			version, _, err := key.GetStringValue("pv")
			key.Close()
			version = strings.TrimSpace(version)
			if err == nil && version != "" && version != "0.0.0.0" {
				return version
			}
		}
	}
	return ""
}

// IsPhysicalInterface reads the Windows hardware flag for Ethernet and WLAN.
func IsPhysicalInterface(index int) bool {
	if index <= 0 {
		return false
	}
	row := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	const hardwareInterface = 1
	return windows.GetIfEntry2Ex(0, &row) == nil &&
		row.InterfaceAndOperStatusFlags&hardwareInterface != 0 &&
		(row.Type == 6 || row.Type == 71)
}
