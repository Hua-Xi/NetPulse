package mtr

import (
	"encoding/json"
	"testing"
)

func TestHopWirePrecision(t *testing.T) {
	h := Hop{AvgMs: .12678, JitterMs: 0.020000000000000018, P95Ms: 1.9999, LossPct: 100.0 / 3}
	b, e := json.Marshal(h)
	if e != nil {
		t.Fatal(e)
	}
	var v Hop
	if e = json.Unmarshal(b, &v); e != nil || v.AvgMs != .13 || v.JitterMs != .02 || v.P95Ms != 2 || v.LossPct != 33.33 {
		t.Fatal(string(b), e)
	}
}
