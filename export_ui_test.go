package main

import (
	"strings"
	"testing"
)

func TestAcceptanceTreatsMetadataAndDeviceOutputAsText(t *testing.T) {
	b, err := renderAcceptance(Acceptance{
		Title: "验收", Project: "A&B", Tester: "李工", Note: "<script>alert(1)</script>",
		Columns: []string{"设备"}, Rows: [][]string{{"<img src=x onerror=boom>"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	html := string(b)
	for _, want := range []string{"size:A4", "A&amp;B", "李工", "&lt;script&gt;", "&lt;img", "现场签收"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"<script>", "<img ", "http://", "https://"} {
		if strings.Contains(html, bad) {
			t.Errorf("unexpected %q", bad)
		}
	}
}
