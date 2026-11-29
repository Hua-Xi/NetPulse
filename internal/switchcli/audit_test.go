package switchcli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestJoinedTrunkAudit(t *testing.T) {
	a := "hostname left\nstp enable\ntelnet server enable\nlocal-user tech password simple MySensitivePass\ninterface gi1\nport link-type trunk\nport trunk permit vlan 1 100 to 102\n#\ninterface gi2\n"
	b := "hostname right\nno spanning-tree\ninterface gi1\nswitchport mode trunk\nswitchport trunk allowed vlan 1,100-102\nswitchport trunk allowed vlan remove 101\n!\ninterface gi2\n"
	inputs := []ConfigInput{{"left", a}, {"right", b}}
	links := []TrunkLink{{"left", "gi1", "right", "gi1"}, {"left", "gi2", "right", "gi2"}}
	r, e := Audit(inputs, links)
	if e != nil {
		t.Fatal(e)
	}
	data, _ := json.Marshal(r)
	s := string(data)
	for _, want := range []string{"防环", "Telnet", "凭据", "多条链路", "涉及 1 个 VLAN", "101"} {
		if !strings.Contains(s, want) {
			t.Error(want, s)
		}
	}
	if strings.Contains(strings.ToLower(s), "mysensitivepass") {
		t.Fatal("secret escaped")
	}
	r, e = Audit(inputs, links[:1])
	data, _ = json.Marshal(r)
	if e != nil || strings.Contains(string(data), "多条链路") {
		t.Fatal(string(data), e)
	}
	if _, e = Audit(inputs, []TrunkLink{{"left", "bogus", "right", "gi1"}}); e == nil {
		t.Fatal("unknown port")
	}
}
func TestUnknownAndSafeConfigs(t *testing.T) {
	r, e := Audit([]ConfigInput{{"site", "stp enable\nusername op password irreversible-cipher xxxxx\nprotocol inbound ssh"}}, nil)
	if e != nil || len(r) != 0 {
		t.Fatal(r, e)
	}
	if _, e = Audit([]ConfigInput{{"device", "x"}, {"device", "y"}}, nil); e == nil {
		t.Fatal("duplicate name")
	}
}
func TestLogRules(t *testing.T) {
	seen := map[string]bool{}
	for _, rule := range logRules {
		if seen[rule.Pattern] || rule.Action == "" || rule.Title == "" {
			t.Fatal(rule.Pattern)
		}
		seen[rule.Pattern] = true
	}
	if len(seen) < 80 {
		t.Fatal(len(seen))
	}
	for _, line := range []string{"MFLPVLANALARM", "IFNET/3/PHY_UPDOWN", "%SPANTREE-2-BLOCK_PVID_LOCAL", "LINK/3/UPDOWN"} {
		v := TranslateLog(line + " secret: dontprint")
		raw, _ := json.Marshal(v)
		if !v.Matched || strings.Contains(string(raw), "dontprint") {
			t.Fatal(v)
		}
	}
	if TranslateLog("unrecognized line").Matched {
		t.Fatal("invented translation")
	}
}

func TestDualUplinkModeAndGroup(t *testing.T) {
	links := []TrunkLink{{"left", "gi1", "right", "gi1"}, {"left", "gi2", "right", "gi2"}}
	peer := "stp enable\ninterface gi1\n channel-group 23 mode active\n!\ninterface gi2\n channel-group 23 mode passive"
	for _, tc := range []struct{ name, cmd1, cmd2, group, want, forbid string }{
		{"split", "channel-group 1 mode active", "channel-group 2 mode active", "", "不同聚合组", "静态聚合"},
		{"manual", "channel-group 1 mode on", "channel-group 1 mode on", "", "静态聚合", "未说明"},
		{"lacp", "channel-group 1 mode active", "channel-group 1 mode passive", "", "", "上联"},
		{"comware-lacp", "port link-aggregation group 12", "port link-aggregation group 12", "interface Bridge-Aggregation 12\nlink-aggregation mode dynamic", "", "上联"},
		{"comware-static", "port link-aggregation group 12", "port link-aggregation group 12", "interface Bridge-Aggregation12\nundo link-aggregation mode", "静态聚合", "未说明"},
		{"comware-unspecified", "port link-aggregation group 12", "port link-aggregation group 12", "", "未说明", "静态聚合"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := "stp enable\ninterface gi1\n" + tc.cmd1 + "\n#\ninterface gi2\n" + tc.cmd2 + "\n#\n" + tc.group
			f, e := Audit([]ConfigInput{{"left", s}, {"right", peer}}, links)
			raw, _ := json.Marshal(f)
			if e != nil || !strings.Contains(string(raw), tc.want) || strings.Contains(string(raw), tc.forbid) {
				t.Fatal(string(raw), e)
			}
		})
	}
}
func TestTrunkBounds(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 4096; i++ {
		fmt.Fprintf(&b, "interface Gi%d\nswitchport mode trunk\nswitchport trunk allowed vlan 1-4094\n!\n", i)
	}
	if _, e := Audit([]ConfigInput{{"a", b.String()}}, nil); e != nil {
		t.Fatal(e)
	}
	b.WriteString("interface gi4097")
	if _, e := Audit([]ConfigInput{{"a", b.String()}}, nil); e == nil {
		t.Fatal("interface cap")
	}
	if _, e := Audit([]ConfigInput{{"a", strings.Repeat("x", 2<<20+1)}}, nil); e == nil {
		t.Fatal("text cap")
	}
}
