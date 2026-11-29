package switchcli

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestManualRejectsDirectoryJunction(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if e := os.WriteFile(filepath.Join(outside, "secret.pdf"), []byte("private"), 0600); e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, "manuals")
	if out, e := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", path, outside).CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	defer os.Remove(path)
	if _, e := LocalManuals([]string{root}, ""); e == nil {
		t.Fatal("目录联接被列出")
	}
	if e := OpenManual([]string{root}, 0, "secret.pdf"); e == nil {
		t.Fatal("目录联接可打开")
	}
}
