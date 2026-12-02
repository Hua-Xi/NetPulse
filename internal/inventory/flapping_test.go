package inventory

import (
	"netpulse/internal/scanner"
	"testing"
)

func TestFlappingAndRecoveryAcrossDiffAndTimeline(t *testing.T) {
	rep := func(id string, states ...string) scanner.Report {
		r := scanner.Report{ID: id, Source: "scan", Scope: "range"}
		for i, s := range states {
			r.Hosts = append(r.Hosts, scanner.Host{Address: []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"}[i], State: s})
		}
		return r
	}
	old, now := rep("old", "up", "flapping", "flapping"), rep("new", "flapping", "up", "flapping")
	for _, c := range [][]Change{Changes(old, now, nil).Changes, TimelinePair(old, now, nil).Changes} {
		if len(c) != 2 || c[0].Kind != "疑似休眠/抖动" || c[1].Kind != "恢复在线" || c[0].Alert || c[1].Alert {
			t.Fatal(c)
		}
	}
}
