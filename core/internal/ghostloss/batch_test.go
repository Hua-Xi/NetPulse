package ghostloss

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/network"
)

func TestBatchTargetsAndLossAccounting(t *testing.T) {
	targets, err := BatchTargets("192.168.2.10-30，192.168.2.18\n2001:db8::4 192.168.3.5,::ffff:192.168.3.5")
	if err != nil || len(targets) != 23 || targets[20].String() != "192.168.2.30" {
		t.Fatal(targets, err)
	}
	for _, bad := range []string{"", "192.168.2.10-34", "example.net", "192.168.2.30-10", "224.0.0.1", "fe80::1%wlan0"} {
		if _, err := BatchTargets(bad); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	var r BatchRow
	now := time.Now()
	r.add(network.ProbeResult{Online: true, MS: 4}, now)
	r.add(network.ProbeResult{}, now)
	r.add(network.ProbeResult{Unavailable: true}, now)
	r.add(network.ProbeResult{Online: true, MS: 6}, now)
	if r.Lost != 1 || r.Received != 2 || r.LossRate != 33.3 || r.Average != 5 || r.Current != 6 || r.LastLoss != now.UnixMilli() {
		t.Fatal(r)
	}
}

func TestBatchBoundedLifecycle(t *testing.T) {
	var b Batch
	addrs := []string{}
	for i := 1; i <= 24; i++ {
		addrs = append(addrs, fmt.Sprintf("127.0.0.%d", i))
	}
	input := strings.Join(addrs, ",")
	if err := b.Start(input); err != nil {
		t.Fatal(err)
	}
	if status := b.Status(); !status.Running || len(status.Rows) != 24 {
		t.Fatal(status)
	}
	if err := b.Start(input); err == nil {
		t.Fatal("accepted concurrent batch")
	}
	b.Close()
	if b.Status().Running {
		t.Fatal("worker still active")
	}
}
