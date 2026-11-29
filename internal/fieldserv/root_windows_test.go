package fieldserv

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Directory junctions exercise Windows reparse protection on accounts that
// cannot create symbolic links. Both targets live under test-owned directories.
func TestWindowsJunctionDenied(t *testing.T) {
	shared, out := t.TempDir(), t.TempDir()
	if e := os.WriteFile(filepath.Join(out, "outside.txt"), []byte("outside"), 0600); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(shared, "link")
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference='Stop'; New-Item -ItemType Junction -Path $env:NETPULSE_TEST_LINK -Target $env:NETPULSE_TEST_TARGET | Out-Null")
	cmd.Env = append(os.Environ(), "NETPULSE_TEST_LINK="+link, "NETPULSE_TEST_TARGET="+out)
	if b, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("create test junction: %v %s", e, b)
	}
	defer os.Remove(link)
	r, e := openRoot(shared)
	if e != nil {
		t.Fatal(e)
	}
	defer r.dir.Close()
	for _, name := range []string{"link", "link/outside.txt"} {
		if f, e := r.open(name); e == nil {
			f.Close()
			t.Fatalf("opened junction path %q", name)
		}
	}
}
