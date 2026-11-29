package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanCLIImportAndExport(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "asset.xml")
	out := filepath.Join(dir, "asset.csv")
	if err := os.WriteFile(source, []byte("<nmaprun><host><status state='up'/><address addr='192.168.1.8'/></host></nmaprun>"), 0600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	args := []string{"scan", "-import", source, "-targets", "192.168.1.0/24", "-preset", "hosts", "-export", out}
	if err := run(args, &b, &b); err != nil {
		t.Fatal(err)
	}
	d, e := os.ReadFile(out)
	if e != nil || !strings.Contains(string(d), "192.168.1.8") {
		t.Fatal(e)
	}
	if run(args, &b, &b) == nil {
		t.Fatal("existing export overwritten")
	}
	if run([]string{"scan", "-targets", "192.168.1.0/24", "-ports", "80"}, &b, &b) == nil {
		t.Fatal("active range accepted")
	}
}
