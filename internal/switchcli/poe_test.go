package switchcli

import (
	"bufio"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func TestPoeCycleApprovalAndWhitelist(t *testing.T) {
	for _, v := range []string{"huawei", "h3c", "ruijie", "cisco"} {
		cmd, e := poePlan(v, "GigabitEthernet1/0/7")
		if e != nil {
			t.Fatal(e)
		}
		for _, s := range []string{cmd.off, cmd.on} {
			if risky, e := NeedsApproval(s); !risky || e != nil {
				t.Fatal(v, s, e)
			}
		}
		read, e := Plan(v, "poe-status", "")
		if e != nil {
			t.Fatal(e)
		}
		if risky, _ := NeedsApproval(read[0]); risky {
			t.Fatal(read)
		}
		if _, e := new(Session).CyclePoE(context.Background(), v, "GE1/0/1", false); e == nil {
			t.Fatal("missing confirmation")
		}
	}
	for _, v := range []string{"Vlan1", "Gi1/0/1;shutdown", "interface range gi1/1-2", "Port-channel1"} {
		if _, e := poePlan("cisco", v); e == nil {
			t.Fatal(v)
		}
	}
	if plainPoEMode("cisco", "Gi1/2", "interface Gi1/2\npower inline static max 12000") || plainPoEMode("h3c", "GE1/0/1", "interface GE1/0/1\nundo poe enable") {
		t.Fatal("would overwrite existing port policy")
	}
}
func TestCycleRestoresWhenCancelled(t *testing.T) {
	for _, cancelAfterOff := range []bool{false, true} {
		client, server := net.Pipe()
		s := &Session{wire: client, done: make(chan struct{})}
		go s.pump()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		commands := make(chan []string, 1)
		go func() {
			defer server.Close()
			_, _ = io.WriteString(server, "SW#")
			scan := bufio.NewScanner(server)
			var got []string
			for scan.Scan() {
				line := strings.TrimSpace(scan.Text())
				got = append(got, line)
				prompt := "SW(config-if)#"
				switch line {
				case "configure terminal":
					prompt = "SW(config)#"
				case "do show running-config interface Gi1/0/1":
					prompt = "interface GigabitEthernet1/0/1\r\nSW(config-if)#"
				case "power inline never":
					if cancelAfterOff {
						cancel()
					}
				case "end":
					prompt = "SW#"
				}
				_, _ = io.WriteString(server, "\r\n"+prompt)
				if line == "end" {
					break
				}
			}
			commands <- got
		}()
		if err := s.Ready(ctx); err != nil {
			t.Fatal(err)
		}
		_, e := s.cyclePoE(ctx, "cisco", "Gi1/0/1", true, time.Millisecond)
		s.Close()
		cancel()
		if (e != nil) != cancelAfterOff {
			t.Fatal(cancelAfterOff, e)
		}
		got := strings.Join(<-commands, "|")
		if !strings.HasSuffix(got, "power inline never|power inline auto|end") {
			t.Fatal(got)
		}
	}
}
