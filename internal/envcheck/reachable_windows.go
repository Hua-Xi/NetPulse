package envcheck

import (
	"context"
	"golang.org/x/sys/windows"
	"net"
	"net/netip"
	"unsafe"
)

// netioapi.h MIB_IPNET_ROW2, including the SOCKADDR_INET union's IPv4 view.
type neighborRow struct {
	Address   windows.RawSockaddrInet4
	IPv6Tail  [12]byte
	Index     uint32
	LUID      uint64
	MAC       [32]byte
	MACLength uint32
	State     uint32
	Flags     byte
	_         [3]byte
	Elapsed   uint32
}
type neighborTable struct {
	Count uint32
	_     uint32 // NET_LUID aligns the first native row to eight bytes on Windows.
	First neighborRow
}

func currentNeighbor(r neighborRow) bool {
	const reachable = 5 // NL_NEIGHBOR_STATE.NlnsReachable
	return r.Address.Family == windows.AF_INET && r.State == reachable && r.Flags&2 == 0 && r.MACLength == 6
}
func ReachableNeighbors(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	if ctx.Err() != nil {
		return out
	}
	dll := windows.NewLazySystemDLL("iphlpapi.dll")
	get := dll.NewProc("GetIpNetTable2")
	free := dll.NewProc("FreeMibTable")
	if get.Find() != nil || free.Find() != nil {
		return out
	}
	var table *neighborTable
	code, _, _ := get.Call(windows.AF_INET, uintptr(unsafe.Pointer(&table)))
	if code != 0 || table == nil {
		return out
	}
	defer free.Call(uintptr(unsafe.Pointer(table)))
	if table.Count > 1<<20 {
		return out
	}
	for _, r := range unsafe.Slice(&table.First, int(table.Count)) {
		if currentNeighbor(r) {
			out[netip.AddrFrom4(r.Address.Addr).String()] = true
		}
	}
	return out
}

// IPv6Neighbors returns observed link-local neighbors of the selected adapter.
func IPv6Neighbors(index int) map[string]string {
	out := map[string]string{}
	dll := windows.NewLazySystemDLL("iphlpapi.dll")
	get, free := dll.NewProc("GetIpNetTable2"), dll.NewProc("FreeMibTable")
	if get.Find() != nil || free.Find() != nil {
		return out
	}
	var table *neighborTable
	code, _, _ := get.Call(windows.AF_INET6, uintptr(unsafe.Pointer(&table)))
	if code != 0 || table == nil {
		return out
	}
	defer free.Call(uintptr(unsafe.Pointer(table)))
	if table.Count > 1<<20 {
		return out
	}
	for _, row := range unsafe.Slice(&table.First, int(table.Count)) {
		if row.Address.Family != windows.AF_INET6 || int(row.Index) != index || row.State < 2 || row.State > 6 || row.Flags&2 != 0 || row.MACLength != 6 {
			continue
		}
		var addr [16]byte
		copy(addr[:4], row.Address.Addr[:])
		copy(addr[4:12], row.Address.Zero[:])
		copy(addr[12:], row.IPv6Tail[:4])
		ip := netip.AddrFrom16(addr)
		if ip.IsLinkLocalUnicast() {
			out[ip.String()] = net.HardwareAddr(row.MAC[:6]).String()
		}
		if len(out) >= 512 {
			break
		}
	}
	return out
}
