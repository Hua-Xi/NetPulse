package firewall

import (
	"context"
	"strings"
	"testing"
)

func TestRuleBoundaries(t *testing.T) {
	p := policy{Active: 2, Profiles: []Profile{{Name: "专用", Enabled: true}}, Rules: []ruleData{{"allow", 2, 17, "69,510-515", true, true}, {"unrelated", 4, 17, "*", false, false}, {"TCP only", 2, 6, "514", false, false}, {"all", 7, 256, "*", false, false}, {"RPC dynamic", 2, 17, "RPC", true, false}}}
	r := analyze(p, "UDP", 514)
	if len(r.Rules) != 2 || !r.Rules[0].Conditional || !strings.Contains(r.Conclusion, "阻止规则优先") {
		t.Fatal(r)
	}
	for v, w := range map[string]bool{"69": false, "514": true, "510-514": true, "514-513": false, "RPC": false, "1-65536": false} {
		if matchPort(v, 514) != w {
			t.Fatal(v)
		}
	}
	for _, p := range []int{-1, 65536} {
		if _, e := Check(context.Background(), "tcp", p); e == nil {
			t.Fatal(p)
		}
	}
	if _, e := Check(context.Background(), "tcp;test", 514); e == nil {
		t.Fatal("untrusted protocol")
	}
}
func TestProfilesAndNoRules(t *testing.T) {
	if matchPort("8080,", 514) {
		t.Fatal("trailing comma widened an explicit port filter")
	}
	p := policy{Active: 6, Profiles: []Profile{{Name: "公用", Enabled: true, BlockAll: true}, {Name: "专用", Enabled: false}}}
	r := analyze(p, "UDP", 69)
	if !strings.Contains(r.Conclusion, "已关闭") || !strings.Contains(r.Conclusion, "阻止所有") || len(r.Rules) != 0 {
		t.Fatal(r)
	}
	r = analyze(policy{}, "TCP", 80)
	if !strings.Contains(r.Conclusion, "没有读到") {
		t.Fatal(r)
	}
}
