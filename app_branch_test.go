package main

import (
	"context"
	"strings"
	"testing"
)

func TestBranchBindingsRejectUnknownAndScopeExpressions(t *testing.T) {
	a := &App{ctx: context.Background()}
	trees, e := a.BranchTrees()
	if e != nil || len(trees) != 3 {
		t.Fatalf("builtins: %v", e)
	}
	if _, e = a.RunBranchProbe(trees[0].Name, "dual", "", 0); e == nil {
		t.Fatal("ending was executable")
	}
	if _, e = a.RunBranchProbe("not-imported", "shell", "", 0); e == nil {
		t.Fatal("unknown book was executable")
	}
	for _, action := range []string{"scan", "ssl_check", "port_check", "snmp"} {
		for _, target := range []string{"192.168.1.0/24", "127.0.0.1,192.168.1.1", "https://name:secret@example.org/path", "224.0.0.1"} {
			level, why := a.branchMeasure(a.ctx, action, target, 0)
			if level != "yellow" || !strings.Contains(why, "单个设备 IP") {
				t.Fatalf("%s accepted %q: %s", action, target, why)
			}
		}
	}
}
