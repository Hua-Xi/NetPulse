package switchcli

import (
	"bufio"
	"context"
	"io"
	"net"
	"netpulse/data"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestIdentityFamilies(t *testing.T) {
	for _, q := range []struct {
		text string
		id   Identity
	}{
		{"Huawei Versatile Routing Platform\nHUAWEI S5735-L24T4X-A1 Routing Switch\n<Huawei>", Identity{"huawei", "VRP", "S5735-L24T4X-A1"}},
		{"H3C Comware Software, Version 7.1.070\nH3C S5130S-28P-EI", Identity{"h3c", "Comware V7", "S5130S-28P-EI"}},
		{"H3C Comware Software, Version 5.20\nH3C S5120-28P-LI", Identity{"h3c", "Comware V5", "S5120-28P-LI"}},
		{"Ruijie RGOS\nRG-S2910-24GT4SFP-L\nRuijie>", Identity{"ruijie", "RGOS", "RG-S2910-24GT4SFP-L"}},
		{"Cisco IOS Software, C9200L-24T-4G\nSwitch>", Identity{"cisco", "IOS", "C9200L-24T-4G"}},
		{"TP-LINK JetStream TL-SG3428X", Identity{"tplink", "TP-Link 商用", "TL-SG3428X"}},
		{"ZTE ZXR10 5950-28TM", Identity{"zte", "ZXR10", "ZXR10 5950-28TM"}},
		{"Switch>", Identity{}},
	} {
		if got := Identify(q.text); got != q.id {
			t.Errorf("%q: %#v", q.text, got)
		}
	}
}
func TestSessionVersionProbe(t *testing.T) {
	a, b := net.Pipe()
	s := &Session{wire: a, done: make(chan struct{})}
	go s.pump()
	defer s.Close()
	defer b.Close()
	received := make(chan string, 1)
	go func() {
		io.WriteString(b, "Switch>")
		cmd, _ := bufio.NewReader(b).ReadString('\n')
		received <- cmd
		io.WriteString(b, "Cisco IOS Software WS-C2960-24TT-L\r\nSwitch>")
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if e := s.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	id, e := s.Identify(ctx)
	if e != nil || id.Model != "WS-C2960-24TT-L" {
		t.Fatal(id, e)
	}
	if cmd := <-received; strings.TrimSpace(cmd) != "show version" {
		t.Fatal(cmd)
	}
	if _, e = s.Identify(ctx); e != nil {
		t.Fatal(e)
	}
}
func TestNoProbeAtBootOrLogin(t *testing.T) {
	for _, p := range []string{"BootROM>", "ROMMON#", "Password:", "Username>", "BootWare>", "Continue [Y/N]?"} {
		s := &Session{log: []byte(p)}
		if _, e := s.Identify(context.Background()); e == nil {
			t.Fatal(p)
		}
	}
}
func TestManualCoverage(t *testing.T) {
	if len(data.SwitchManual) > 500000 {
		t.Fatal("离线手册超出预算")
	}
	for _, v := range []string{"huawei", "h3c", "cisco", "ruijie", "zte", "tplink"} {
		for _, w := range []string{"VLAN", "Trunk", "LACP", "根桥", "错包", "TDR", "DHCP", "改密", "保存", "报错"} {
			if len(SearchManual(v, w)) == 0 {
				t.Errorf("%s %s", v, w)
			}
		}
	}
	if len(SearchManual("cisco", "不存在词条")) != 0 {
		t.Fatal("误匹配")
	}
}
func TestLocalManualSelection(t *testing.T) {
	root := t.TempDir()
	d := filepath.Join(root, "manuals")
	if e := os.Mkdir(d, 0700); e != nil {
		t.Fatal(e)
	}
	for _, n := range []string{"S5735 操作手册.PDF", "S5735.exe", "别的设备.md"} {
		if e := os.WriteFile(filepath.Join(d, n), []byte("sample"), 0600); e != nil {
			t.Fatal(e)
		}
	}
	files, e := LocalManuals([]string{root, root}, "S5735-L24T")
	if e != nil || len(files) != 1 || files[0].Name != "S5735 操作手册.PDF" {
		t.Fatal(files, e)
	}
	for _, n := range []string{"../secret.pdf", "C:\\secret.pdf", "x.pdf:payload.txt", "S5735.exe", "a/b.txt", "a\\b.pdf"} {
		if e := OpenManual([]string{root}, 0, n); e == nil {
			t.Fatal(n)
		}
	}
	if e := OpenManual([]string{root}, 4, "S5735 操作手册.PDF"); e == nil {
		t.Fatal("越界目录")
	}
}
func TestRescuePreservesConfig(t *testing.T) {
	for _, v := range []string{"huawei", "h3c", "ruijie", "cisco"} {
		g, e := Rescue(v)
		if e != nil || !strings.Contains(g.Warning, "严禁") || len(g.Steps) < 4 || !strings.HasPrefix(g.SupportURL, "https://") {
			t.Fatal(g, e)
		}
		cmds, _ := Plan(v, "backup", "")
		if g.BackupCommand != cmds[0] {
			t.Fatal(g)
		}
	}
	if _, e := Rescue("unknown"); e == nil {
		t.Fatal("未知系统")
	}
}
