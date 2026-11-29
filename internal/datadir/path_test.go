package datadir

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDirectorySelection(t *testing.T) {
	drive, local, override := t.TempDir(), t.TempDir(), t.TempDir()
	exe := filepath.Join(drive, "NetPulse.exe")
	marker := filepath.Join(drive, "portable.txt")
	if got := resolve(exe, "", local); got.Path != filepath.Join(local, "NetPulse") || got.WebViewDir() != "" {
		t.Fatal(got)
	}
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"NetPulse.exe", "netpulse-cli.exe"} {
		v := resolve(filepath.Join(drive, name), "", local)
		if !v.Portable || v.Path != filepath.Join(drive, "portable-data") || v.WebViewDir() != filepath.Join(v.Path, "WebView2") {
			t.Fatal(v)
		}
	}
	if v := resolve(exe, override, local); v.Path != override || v.Portable {
		t.Fatal(v)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(marker, 0700); err != nil {
		t.Fatal(err)
	}
	if v := resolve(exe, "", local); v.Portable {
		t.Fatal("directory used as marker")
	}
}
