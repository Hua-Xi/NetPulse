//go:build windows

package fieldtarget

import "netpulse/internal/envcheck"

func IsPhysical(index int) bool { return envcheck.IsPhysicalInterface(index) }
