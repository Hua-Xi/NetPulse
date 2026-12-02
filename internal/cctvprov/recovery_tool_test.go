package cctvprov

import "testing"

func TestInstalledVendorToolIdentity(t *testing.T) {
	for _, n := range []string{"SADPTool.exe", "SADP", "HiTools Delivery.exe"} {
		if toolName(n) == "" {
			t.Fatal(n)
		}
	}
	for _, n := range []string{"SADPTool.exe -mode setup", "SADP Uninstaller.exe", "NotHiTools Delivery"} {
		if toolName(n) != "" {
			t.Fatal(n)
		}
	}
	if !toolPublisher("HANGZHOU HIKVISION DIGITAL TECHNOLOGY CO., LTD.") || toolPublisher("Unrelated Hikvision Digital Technology Co., Ltd.") {
		t.Fatal("publisher")
	}
	const path = `C:\Program Files (x86)\SADPTool\SADPTool.exe`
	for _, value := range []string{path + ",0", `"` + path + `",0`, path} {
		if displayIconPath(value) != path {
			t.Fatal(value)
		}
	}
	if displayIconPath(`"`+path+`" --uninstall`) != "" {
		t.Fatal("command accepted")
	}
}
