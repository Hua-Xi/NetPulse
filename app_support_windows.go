package main

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// SupportSystem returns just the OS release and build. It is safe to copy into a help message.
func (a *App) SupportSystem() string {
	v := windows.RtlGetVersion()
	name := fmt.Sprintf("Windows NT %d.%d", v.MajorVersion, v.MinorVersion)
	if v.ProductType != 1 {
		name = "Windows Server"
	} else if v.MajorVersion == 6 && v.MinorVersion == 1 {
		name = "Windows 7"
	} else if v.MajorVersion == 10 {
		name = "Windows 10"
		if v.BuildNumber >= 22000 {
			name = "Windows 11"
		}
	}
	return fmt.Sprintf("%s (Build %d)", name, v.BuildNumber)
}
