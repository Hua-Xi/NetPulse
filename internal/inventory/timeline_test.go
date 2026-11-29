package inventory

import (
	"context"
	"errors"
	"netpulse/internal/scanner"
	"testing"
)

func TestTimelineScopeAndEvents(t *testing.T) {
	old := scanner.Report{ID: "a", Time: "2026-01-01T00:00:00Z", Scope: "net1", Source: "tcp", Hosts: []scanner.Host{{Address: "192.0.2.1", State: "up", MAC: "02:00:00:00:00:01"}, {Address: "192.0.2.2", State: "up"}}}
	next := scanner.Report{ID: "c", Time: "2026-01-01T00:02:00Z", Scope: "net1", Source: "tcp", Hosts: []scanner.Host{{Address: "192.0.2.1", State: "up", MAC: "02:00:00:00:00:02", Services: []scanner.Service{{Port: 3389, Protocol: "tcp", State: "open"}, {Port: 80, Protocol: "tcp", State: "open"}}}, {Address: "192.0.2.3", State: "up"}}}
	other := old
	other.ID = "b"
	other.Scope = "net2"
	other.Time = "2026-01-01T00:01:00Z"
	rows, e := BuildTimeline(context.Background(), []scanner.Report{next, other, old}, nil)
	if e != nil || len(rows) != 3 || rows[0].Before != "a" || rows[1].Before != "" {
		t.Fatal(rows, e)
	}
	kinds := map[string]bool{}
	for _, c := range rows[0].Changes {
		kinds[c.Kind] = true
		if c.Kind == "新观察到高危端口" && c.Detail != "3389/tcp；也可能是上次没有检查这些端口" {
			t.Fatal(c)
		}
	}
	for _, k := range []string{"新增陌生设备", "疑似离线", "MAC 变更", "新观察到高危端口"} {
		if !kinds[k] {
			t.Fatal(k, rows)
		}
	}
	if r := TimelinePair(next, old, nil); r.Before != "" {
		t.Fatal(r)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, e = BuildTimeline(ctx, []scanner.Report{old}, nil); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
