package diag

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinVendorsAndAddressKinds(t *testing.T) {
	cases := map[string]string{"e0:06:30:00:00:01": "HUAWEI", "04-a9-59-00-00-01": "H3C", "e8:0a:b9:00:00:01": "Cisco", "f0:74:8d:00:00:01": "Ruijie", "0c:75:d2:00:00:01": "Hikvision", "74:c9:29:00:00:01": "Dahua", "88:26:3f:00:00:01": "Uniview", "34:f7:16:00:00:01": "TP-LINK", "d0:43:1e:00:00:01": "Dell", "e4:c7:67:00:00:01": "Intel", "00:50:56:00:00:01": "VMware", "02:00:00:00:00:01": "随机", "ff:ff:ff:ff:ff:ff": "广播", "invalid": "未知"}
	for mac, want := range cases {
		if got := LookupVendor(mac); !strings.Contains(got, want) {
			t.Errorf("%s got %s want %s", mac, got, want)
		}
	}
}

func TestBrokenOUIDoesNotReplaceExistingTable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte("prefix,vendor\nnothex,Example"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadOUI(path); err == nil {
		t.Fatal("accepted malformed prefix")
	}
	if !strings.Contains(LookupVendor("00:50:56:00:00:01"), "VMware") {
		t.Fatal("lost existing table")
	}
}
