package switchcli

import (
	"strings"
	"testing"
)

func TestConfigDiffBoundaries(t *testing.T) {
	d, e := Diff("aaa\r\n", "aaa\n")
	if e != nil || len(d.Lines) != 0 {
		t.Fatal(d, e)
	}
	d, e = Diff("one\npassword 123\nold", "one\npassword 456\nnew\nextra")
	if e != nil || d.Added != 3 || d.Removed != 2 {
		t.Fatal(d, e)
	}
	for _, l := range d.Lines {
		if strings.Contains(l.Text, "123") || strings.Contains(l.Text, "456") {
			t.Fatal("secret exposed")
		}
	}
	d, e = Diff("a\n"+strings.Repeat("k\n", 20)+"x", "b\n"+strings.Repeat("k\n", 20)+"y")
	if e != nil || len(d.Lines) != 11 || d.Lines[5].Kind != "gap" {
		t.Fatal(d, e)
	}
	d, e = Diff("", "new")
	if e != nil || d.Added != 1 || d.Removed != 0 {
		t.Fatal(d, e)
	}
}
