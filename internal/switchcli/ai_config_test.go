package switchcli

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestAIConfigValidatesWholeBatch(t *testing.T) {
	for _, bad := range []string{"reload", "reset saved-configuration", "erase startup-config", "erase start", "format flash:", "reboot", "do reload", "shutdown", "vlan 4095", "vlan 20;reload", "vlan 20\r", "description A\x1b"} {
		if _, e := ConfigLines("cisco", "configure terminal\n"+bad+"\nend"); e == nil {
			t.Fatal(bad)
		}
	}
	for _, vendor := range []string{"cisco", "h3c", "huawei", "ruijie"} {
		start, end := "configure terminal", "end"
		if vendor == "huawei" || vendor == "h3c" {
			start, end = "system-view", "return"
		}
		if _, err := ConfigLines(vendor, start+"\nvlan 310\n"+end); err != nil {
			t.Fatal(err)
		}
	}
}
func TestAIConfigWaitsForPrompt(t *testing.T) {
	client, server := net.Pipe()
	defer server.Close()
	s := &Session{wire: client, Protocol: "ssh", log: []byte("Cisco IOS\r\nSwitch#"), done: make(chan struct{})}
	go s.pump()
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	got := make(chan []string, 1)
	go func() {
		var seen []string
		r := bufio.NewReader(server)
		for i := 0; i < 3; i++ {
			line, err := r.ReadString('\n')
			if err != nil {
				break
			}
			seen = append(seen, strings.TrimSpace(line))
			_, err = server.Write([]byte("accepted\r\nSwitch#"))
			if err != nil {
				break
			}
		}
		got <- seen
	}()
	if _, err := s.ApprovedConfig(ctx, "huawei", "system-view\nvlan 40\nreturn"); err == nil {
		t.Fatal("connected vendor mismatch allowed")
	}
	out, err := s.ApprovedConfig(ctx, "cisco", "configure terminal\nvlan 40\nend")
	if err != nil || !strings.Contains(out, "accepted") {
		t.Fatal(out, err)
	}
	if lines := <-got; strings.Join(lines, ",") != "configure terminal,vlan 40,end" {
		t.Fatal(lines)
	}
}

func TestRoutineConfigScopesAndLimit(t *testing.T) {
	cases := []struct{ vendor, commands string }{
		{"cisco", "configure terminal\ninterface GigabitEthernet1/0/1\nswitchport mode trunk\nswitchport trunk allowed vlan 10,20-30\npower inline auto\nchannel-group 1 mode active\nexit\ninterface Vlan10\nip address 10.0.0.1 255.255.255.0\nexit\nrouter ospf 1\nnetwork 10.0.0.0 0.0.0.255 area 0\nexit\nip route 10.8.0.0 255.255.0.0 10.0.0.2\nip access-list standard office\npermit host 10.0.0.3\nexit\nntp server 10.0.0.8\nlogging host 10.0.0.9\nend"},
		{"huawei", "system-view\nospf 1\narea 0\nnetwork 10.0.0.0 0.0.0.255\nquit\nquit\ninterface Vlanif10\nip address 10.0.0.1 255.255.255.0\nreturn"},
	}
	for _, c := range cases {
		if _, err := ConfigLines(c.vendor, c.commands); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []int{28, 29} {
		_, err := ConfigLines("cisco", "configure terminal\n"+strings.Repeat("ntp server 10.0.0.1\n", n)+"end")
		if (err == nil) != (n == 28) {
			t.Fatal(n, err)
		}
	}
	for _, line := range []string{"save", "write memory", "do show run", "exit", "logging host 10.0.0.1;reload", "permit any", "delete flash:"} {
		if _, err := ConfigLines("cisco", "configure terminal\n"+line+"\nend"); err == nil {
			t.Fatal(line)
		}
	}
}
