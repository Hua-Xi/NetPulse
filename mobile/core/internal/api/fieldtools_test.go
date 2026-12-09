package api

import (
	"net/http/httptest"
	"netpulse.mobile/internal/toolbox"
	"strings"
	"testing"
)

func TestSubnetRequestOptionalSplit(t *testing.T) {
	for _, tc := range []struct {
		body      string
		wantParts int
	}{
		{`{"cidr":"10.0.2.15/24"}`, 1},
		{`{"cidr":"10.0.2.15/24","bits":0}`, 0},
		{`{"cidr":"10.0.2.15/24","bits":26}`, 4},
		{`{"cidr":"0.0.0.0/0","bits":0}`, 1},
	} {
		req := httptest.NewRequest("POST", "/api/fieldtools/subnet", strings.NewReader(tc.body))
		raw, err := new(Server).fieldToolsRequest(req, "subnet")
		if tc.wantParts == 0 {
			if err == nil {
				t.Errorf("unexpected success for %s", tc.body)
			}
		} else if err != nil || len(raw.(toolbox.Network).Parts) != tc.wantParts {
			t.Errorf("%s: got %+v, %v", tc.body, raw, err)
		}
	}
}
