package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalCameraPreviewCLI(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	file := filepath.Join(t.TempDir(), "cameras.json")
	valid := `{"devices":[{"ip":"192.0.2.14","vendor":"dahua"}],"change":{"name":"北门"}}`
	if err := os.WriteFile(file, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cameraCLI([]string{"-file", file}, strings.NewReader(""), &out, &out); err != nil || !strings.Contains(out.String(), "北门") {
		t.Fatal(err, out.String())
	}
	if err := cameraCLI([]string{"-file", file, "-apply"}, strings.NewReader("取消\n"), &out, &out); err == nil {
		t.Fatal("skipped confirmation")
	}
	if err := os.WriteFile(file, []byte(`{"password":"must-not-echo"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := cameraCLI([]string{"-file", file}, nil, &out, &out); err == nil || strings.Contains(err.Error(), "must-not-echo") {
		t.Fatal("accepted secret in job file")
	}
}
func TestSwitchManualCLI(t *testing.T) {
	var out bytes.Buffer
	if err := run([]string{"switch", "manual", "-vendor", "h3c", "-q", "VLAN"}, &out, &out); err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Vendor, Title string }
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) == 0 {
		t.Fatal(err, out.String())
	}
	for _, row := range rows {
		if row.Vendor != "h3c" {
			t.Fatal(row)
		}
	}
}
