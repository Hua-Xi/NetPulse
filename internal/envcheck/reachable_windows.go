package envcheck

import (
	"context"
	"golang.org/x/sys/windows"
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
