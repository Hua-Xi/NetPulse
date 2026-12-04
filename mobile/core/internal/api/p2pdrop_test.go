// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestAndroidDropName(t *testing.T) {
	for input, name := range map[string]string{
		" G5288 ": "G5288",
		"设备 A":    "设备 A",
		"":        "android",
		"　 ":      "android",
	} {
		if got := androidDropName(input); got != name {
			t.Errorf("model %q: got %q, want %q", input, got, name)
		}
	}
	if got := androidDropName(strings.Repeat("中", 54)); !utf8.ValidString(got) || len(got) != 159 {
		t.Errorf("expected a valid name within the beacon limit, got %q", got)
	}
}
