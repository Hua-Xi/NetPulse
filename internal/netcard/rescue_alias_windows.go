//go:build windows

package netcard

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// MIB_UNICASTIPADDRESS_ROW has an eight-byte aligned LUID even in 32-bit Windows.
// An explicit pad after SOCKADDR_INET keeps the native layout on all Go architectures.
type unicastRow struct {
	Address           windows.RawSockaddrInet6
	_                 [4]byte
	Luid              uint64
	Index             uint32
	PrefixOrigin      uint32
	SuffixOrigin      uint32
	ValidLifetime     uint32
	PreferredLifetime uint32
	Prefix            uint8
	SkipAsSource      uint8
	_                 [2]byte
	DadState          uint32
	Scope             uint32
	Created           windows.Filetime
}

var (
	_              [80]byte = [unsafe.Sizeof(unicastRow{})]byte{}
	_              [32]byte = [unsafe.Offsetof(unicastRow{}.Luid)]byte{}
	_              [72]byte = [unsafe.Offsetof(unicastRow{}.Created)]byte{}
	rescueIPHelper          = windows.NewLazySystemDLL("iphlpapi.dll")
	initializeRow           = rescueIPHelper.NewProc("InitializeUnicastIpAddressEntry")
	getRow                  = rescueIPHelper.NewProc("GetUnicastIpAddressEntry")
	createRow               = rescueIPHelper.NewProc("CreateUnicastIpAddressEntry")
	deleteRow               = rescueIPHelper.NewProc("DeleteUnicastIpAddressEntry")
	convertGuid             = rescueIPHelper.NewProc("ConvertInterfaceGuidToLuid")
)

func nativeRow(proc *windows.LazyProc, row *unicastRow) error {
	if err := proc.Find(); err != nil {
		return err
	}
	code, _, _ := proc.Call(uintptr(unsafe.Pointer(row)))
	if code != 0 {
		return syscall.Errno(code)
	}
	return nil
}
func aliasRow(a Adapter, x Address) (row unicastRow, err error) {
	guid, err := windows.GUIDFromString("{" + strings.Trim(a.ID, "{}") + "}")
	if err != nil {
		return row, ErrAdapterChanged
	}
	ip, err := netip.ParseAddr(x.IP)
	if err != nil || !ip.Is4() {
		return row, errors.New("辅助地址须为 IPv4")
	}
	if err = initializeRow.Find(); err != nil {
		return row, err
	}
	initializeRow.Call(uintptr(unsafe.Pointer(&row)))
	if err = convertGuid.Find(); err != nil {
		return row, err
	}
	code, _, _ := convertGuid.Call(uintptr(unsafe.Pointer(&guid)), uintptr(unsafe.Pointer(&row.Luid)))
	if code != 0 {
		return row, ErrAdapterChanged
	}
	addr := (*windows.RawSockaddrInet4)(unsafe.Pointer(&row.Address))
	addr.Family = windows.AF_INET
	addr.Addr = ip.As4()
	row.Prefix = uint8(x.Prefix)
	row.PrefixOrigin = 1
	row.SuffixOrigin = 1
	if x.Skip {
		row.SkipAsSource = 1
	} else {
		row.SkipAsSource = 0
	}
	return row, nil
}
func (r unicastRow) stamp() uint64 {
	return uint64(r.Created.HighDateTime)<<32 | uint64(r.Created.LowDateTime)
}
func (WindowsExecutor) aliasStamp(a Adapter, x Address) (uint64, error) {
	row, err := aliasRow(a, x)
	if err != nil {
		return 0, err
	}
	if err = nativeRow(getRow, &row); err != nil {
		if errors.Is(err, windows.ERROR_NOT_FOUND) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return 0, nil
		}
		return 0, err
	}
	if int(row.Index) != a.Index || int(row.Prefix) != x.Prefix || row.PrefixOrigin != 1 {
		return 0, nil
	}
	return row.stamp(), nil
}
func (WindowsExecutor) addAlias(ctx context.Context, a Adapter, x Address) (entry ownedAlias, err error) {
	row, err := aliasRow(a, x)
	if err != nil {
		return entry, err
	}
	if err = ctx.Err(); err != nil {
		return entry, err
	}
	// IP Helper creates a runtime unicast address without changing DHCP, DNS, or the default route.
	if err = nativeRow(createRow, &row); err != nil {
		return entry, err
	}
	if err = nativeRow(getRow, &row); err != nil {
		return entry, errors.Join(err, nativeRow(deleteRow, &row))
	}
	entry = ownedAlias{x, row.stamp()}
	if entry.Stamp == 0 {
		return entry, errors.Join(errors.New("Windows 无法确认新地址标识"), nativeRow(deleteRow, &row))
	}
	wait, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		switch row.DadState {
		case 4:
			return entry, nil // IpDadStatePreferred
		case 1: // IpDadStateTentative
		default:
			return entry, errors.New("辅助 IP 未通过重复地址检测，请检查地址占用情况")
		}
		select {
		case <-wait.Done():
			return entry, wait.Err()
		case <-ticker.C:
		}
		if err = nativeRow(getRow, &row); err != nil {
			return entry, err
		}
		if row.stamp() != entry.Stamp {
			return entry, errors.New("地址已被其他程序修改")
		}
	}
}
func (w WindowsExecutor) deleteAlias(a Adapter, x ownedAlias) error {
	row, err := aliasRow(a, x.Address)
	if err != nil {
		return err
	}
	stamp, err := w.aliasStamp(a, x.Address)
	if err != nil {
		return err
	}
	if stamp == 0 {
		return nil
	}
	if stamp != x.Stamp {
		return errors.New("地址已由其他程序重新配置，保留新配置")
	}
	return nativeRow(deleteRow, &row)
}
