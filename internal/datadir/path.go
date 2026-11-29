// Package datadir resolves the shared desktop and CLI storage location.
package datadir

import (
	"os"
	"path/filepath"
)

type Location struct {
	Path     string
	Portable bool
	Custom   bool
}

func Current() Location {
	exe, _ := os.Executable()
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		local, _ = os.UserConfigDir()
	}
	if local == "" {
		local = os.TempDir()
	}
	return resolve(exe, os.Getenv("NETPULSE_HOME"), local)
}

func resolve(exe, override, local string) Location {
	if override != "" {
		if abs, err := filepath.Abs(override); err == nil {
			override = abs
		}
		return Location{Path: override, Custom: true}
	}
	if exe != "" {
		dir := filepath.Dir(exe)
		if marker, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil && marker.Mode().IsRegular() {
			return Location{Path: filepath.Join(dir, "portable-data"), Portable: true, Custom: true}
		}
	}
	return Location{Path: filepath.Join(local, "NetPulse")}
}

// Leave the existing WebView2 profile in place for ordinary installations.
func (l Location) WebViewDir() string {
	if !l.Custom {
		return ""
	}
	return filepath.Join(l.Path, "WebView2")
}
