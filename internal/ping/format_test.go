package ping

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExportedStatsRoundWithoutChangingAccumulators(t *testing.T) {
	original := Stats{AvgMs: 0.123456789, JitterMs: 0.020000000000000018, P95Ms: 1.999999, LossPct: 100.0 / 3}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{`"avgMs":0.12,`, `"jitterMs":0.02`, `"p95Ms":2`, `"lossPercent":33.33,`} {
		if !strings.Contains(string(data), part) {
			t.Fatal(string(data), part)
		}
	}
	if original.AvgMs != 0.123456789 {
		t.Fatal("accumulator changed")
	}
}
