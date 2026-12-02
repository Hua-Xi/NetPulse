// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"strings"
	"testing"
	"testing/fstest"
)

func TestConntrackCounters(t *testing.T) {
	for _, tc := range []struct{ platform, used, total, want string }{
		{"linux", "4\n", "16\n", "剩余 12，剩余占比 75.0%"},
		{"linux", "20", "10", "当前已用 20，剩余 0"},
		{"linux", "-1", "32", ""},
		{"linux", "1", "0", ""},
		{"linux", "?", "25", ""},
		{"windows", "10", "25", ""},
	} {
		input := fstest.MapFS{
			"nf_conntrack_max":   {Data: []byte(tc.total)},
			"nf_conntrack_count": {Data: []byte(tc.used)},
		}
		var out bytes.Buffer
		err := printConntrack(&out, tc.platform, input)
		if tc.want == "" {
			if err == nil || out.Len() != 0 {
				t.Fatalf("invalid counters produced output: %s", &out)
			}
		} else if err != nil || !strings.Contains(out.String(), tc.want) {
			t.Fatalf("unexpected counters: %s (%v)", &out, err)
		}
	}
	if err := printConntrack(&bytes.Buffer{}, "linux", fstest.MapFS{}); err == nil {
		t.Fatal("accepted missing counters")
	}
}
