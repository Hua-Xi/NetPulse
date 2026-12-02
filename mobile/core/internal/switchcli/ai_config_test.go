package switchcli

import (
	"strings"
	"testing"
)

func TestDesktopConfigGrammarAndDestructiveRejection(t *testing.T) {
	valid := "configure terminal\nvlan 30\nname Visitors\nexit\ninterface GigabitEthernet1/0/2\nswitchport mode trunk\nswitchport trunk allowed vlan 30,40\nexit\nend"
	lines, err := ConfigLines("cisco", valid)
	if err != nil || strings.Join(lines, "\n") != valid {
		t.Fatal(lines, err)
	}
	for _, bad := range []string{"reload", "reset saved-configuration", "erase startup-config", "format flash:", "reboot", "write memory", "switchport mode trunk", "vlan 20\rreload"} {
		if got, err := ConfigLines("cisco", "configure terminal\n"+bad+"\nend"); err == nil || got != nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}
