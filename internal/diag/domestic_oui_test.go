package diag

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDomesticPrefixTable(t *testing.T) {
	published, e := os.ReadFile("../../data/oui.csv")
	if e != nil || !bytes.Equal(published, builtinOUI) {
		t.Fatal("distributed table and embedded table differ")
	}
	prefixes, e := parseOUI(published)
	if e != nil || len(prefixes) < 300 {
		t.Fatalf("prefixes=%d err=%v", len(prefixes), e)
	}
	if v := LookupVendor("74:39:89:00:01:02"); !strings.Contains(strings.ToLower(v), "tp-link") {
		t.Fatal(v)
	}
	for _, name := range []string{"huawei", "h3c", "ruijie", "hikvision", "dahua", "uniview", "xiaomi", "synology", "zte", "mercury communication", "tenda"} {
		if !strings.Contains(strings.ToLower(string(published)), name) {
			t.Errorf("missing %s", name)
		}
	}
}
