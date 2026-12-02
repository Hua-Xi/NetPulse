//go:build windows

package netcard

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// Use a private fixture on NTFS, never the machine's real hosts file. Exercise
// ReplaceFileW with an existing backup on the second and subsequent writes.
func TestWindowsHostsBackupRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := []byte("# test\r\n")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	first := RescueRequest{Action: "hostsAdd", IP: "127.0.0.1", Names: "fixture", Enabled: true, Revision: hostsRevision(original)}
	if err := editHosts(path, first, replaceHostsFile); err != nil {
		t.Fatal(err)
	}
	changed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path + hostsBackupSuffix)
	if err != nil || !bytes.Equal(backup, original) {
		t.Fatal(backup, err)
	}
	if err = editHosts(path, RescueRequest{Action: "hostsRestore", Revision: hostsRevision(changed)}, replaceHostsFile); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(restored, original) {
		t.Fatal(restored, err)
	}
	backup, err = os.ReadFile(path + hostsBackupSuffix)
	if err != nil || !bytes.Equal(backup, changed) {
		t.Fatal(backup, err)
	}
}
