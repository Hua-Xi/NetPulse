package mystery

import "testing"

func TestNCSIRequiresIndependentConnectivity(t *testing.T) {
	for _, tc := range []struct{ web, dns, ref, warning bool }{{true, true, true, false}, {false, true, true, true}, {true, false, true, true}, {false, false, false, false}} {
		r := ncsiReport(probeResult{ok: tc.web}, probeResult{ok: tc.dns}, probeResult{ok: tc.ref}, "组策略禁用了主动探测")
		seen := false
		for _, f := range r.Findings {
			if f.Title == "联网图标可能误报" {
				seen = true
			}
		}
		if seen != tc.warning {
			t.Fatal(tc, r)
		}
	}
}
