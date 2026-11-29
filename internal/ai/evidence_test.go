package ai

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestOversizeEvidenceKeepsValidJSONAndMetrics(t *testing.T) {
	v := Object{"routeCount": 244, "routes": make([]string, 244), "note": strings.Repeat("private", 300)}
	for i := range v["routes"].([]string) {
		v["routes"].([]string)[i] = "192.168.10.21"
	}
	b, e := ObservationJSON(v, 400, false)
	if e != nil || len(b) > 400 || !json.Valid(b) || !strings.Contains(string(b), `"partial":true`) || !strings.Contains(string(b), `"routeCount":244`) {
		t.Fatal(string(b), e)
	}
}
