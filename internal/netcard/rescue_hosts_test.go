package netcard

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHostsEditingPreservesBytesBackupAndRevision(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	original := []byte("\uFEFF# note: \xff\r\n  #127.0.0.1\tlocal test.local # retain this\r\n::1 ipv6")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	replace := func(path, tmp, backup string) error {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err = os.WriteFile(backup, data, 0600); err != nil {
			return err
		}
		return os.Rename(tmp, path)
	}
	view, err := hostsView(path)
	if err != nil || len(view.Entries) != 2 || view.Entries[0].Enabled || view.Entries[0].Line != 2 || view.CanRestore {
		t.Fatal(view, err)
	}
	r := RescueRequest{Action: "hostsToggle", Line: 2, Revision: view.Revision, Enabled: true}
	if err = editHosts(path, r, replace); err != nil {
		t.Fatal(err)
	}
	content, _ := os.ReadFile(path)
	if !bytes.Equal(content, bytes.Replace(original, []byte("  #127"), []byte("  127"), 1)) {
		t.Fatal(string(content))
	}
	if editHosts(path, r, replace) == nil {
		t.Fatal("accepted stale revision")
	}
	back, _ := os.ReadFile(path + hostsBackupSuffix)
	if !bytes.Equal(original, back) {
		t.Fatal("backup changed")
	}
	view, err = hostsView(path)
	if err != nil || !view.CanRestore {
		t.Fatal(view, err)
	}
	if err = editHosts(path, RescueRequest{Action: "hostsRestore", Revision: view.Revision}, replace); err != nil {
		t.Fatal(err)
	}
	restored, _ := os.ReadFile(path)
	if !bytes.Equal(restored, original) {
		t.Fatal("lossy restore")
	}
	add := RescueRequest{Action: "hostsAdd", IP: "0.0.0.0", Names: "one.local example", Revision: hostsRevision(original)}
	if err = editHosts(path, add, replace); err != nil {
		t.Fatal(err)
	}
	view, err = hostsView(path)
	if err != nil || len(view.Entries) != 3 || view.Entries[2].Names != "one.local example" || view.Entries[2].Enabled {
		t.Fatal(view, err)
	}
	remove := RescueRequest{Action: "hostsRemove", Revision: view.Revision, Line: view.Entries[2].Line}
	if err = editHosts(path, remove, replace); err != nil {
		t.Fatal(err)
	}
	view, err = hostsView(path)
	if err != nil || len(view.Entries) != 2 {
		t.Fatal(view, err)
	}
}
func TestHostsRejectUnrelatedLinesAndInjectedMappings(t *testing.T) {
	data := []byte("# comment\n127.0.0.1 example\n")
	for _, r := range []RescueRequest{{Action: "hostsRemove", Line: 1}, {Action: "hostsAdd", IP: "127.0.0.1", Names: "a\n10.2.3.4 b"}, {Action: "hostsAdd", IP: "fa%xx", Names: "test"}, {Action: "hostsAdd", IP: "192.0.2.1", Names: "a/b"}, {Action: "hostsToggle", Line: 12}} {
		if _, err := changeHosts(data, r); err == nil {
			t.Fatal(r)
		}
	}
	path := filepath.Join(t.TempDir(), "hosts")
	os.WriteFile(path, data, 0600)
	bad := func(string, string, string) error { return errors.New("locked") }
	if editHosts(path, RescueRequest{Action: "hostsRemove", Revision: hostsRevision(data), Line: 2}, bad) == nil {
		t.Fatal("hidden error")
	}
	remaining, _ := os.ReadFile(path)
	if !bytes.Equal(data, remaining) {
		t.Fatal("partial write")
	}
}

func TestHostsRecoverInterruptedReplace(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hosts")
	before := []byte("127.0.0.1 example\r\n")
	if err := os.WriteFile(path, before, 0600); err != nil {
		t.Fatal(err)
	}
	interrupted := func(original, staged, backup string) error {
		if err := os.Rename(original, backup); err != nil {
			return err
		}
		return errors.New("replacement interrupted")
	}
	err := editHosts(path, RescueRequest{Action: "hostsRemove", Revision: hostsRevision(before), Line: 1}, interrupted)
	if err == nil {
		t.Fatal("interruption hidden")
	}
	data, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(data, before) {
		t.Fatal(data, err)
	}
}
