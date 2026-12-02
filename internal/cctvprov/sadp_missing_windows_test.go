//go:build windows && amd64

package cctvprov

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// An installation without the SDK should give a useful, offline diagnostic.
// Never load a vendor SDK or touch a camera on systems where the DLL exists.
func TestWindowsSADPMissingSDK(t *testing.T) {
	root, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		t.Fatal(err)
	}
	dll := filepath.Join(root, "NetPulse", "HikvisionSADP", "Sadp.dll")
	if _, err := os.Lstat(dll); !errors.Is(err, os.ErrNotExist) {
		t.Skip("requires a host without the optional SDK")
	}
	result, err := ReadSADPSDKRequest(context.Background(), -1, "", "", "")
	if err == nil || !strings.Contains(err.Error(), dll) || !strings.Contains(err.Error(), "海康官方 Win64 SADP SDK") || result.QRText != "" || result.XML != "" {
		t.Fatalf("missing SDK returned %+v, %v", result, err)
	}
}
