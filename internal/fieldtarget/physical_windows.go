//go:build windows

package fieldtarget

import "golang.org/x/sys/windows"

func IsPhysical(index int) bool {
	if index <= 0 {
		return false
	}
	row := windows.MibIfRow2{InterfaceIndex: uint32(index)}
	const hardwareInterface = 1
	return windows.GetIfEntry2Ex(0, &row) == nil && row.InterfaceAndOperStatusFlags&hardwareInterface != 0 && (row.Type == 6 || row.Type == 71)
}
