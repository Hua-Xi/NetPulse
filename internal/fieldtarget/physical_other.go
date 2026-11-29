//go:build !windows

package fieldtarget

func IsPhysical(index int) bool { return false }
