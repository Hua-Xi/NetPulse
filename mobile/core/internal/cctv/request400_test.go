// SPDX-License-Identifier: GPL-3.0-only
package cctv

import (
	"archive/zip"
	"bytes"
	"io"
	"net/url"
	"strings"
	"testing"
)

func Test400EscapedFoldersAreReversibleAndWindowsDistinct(t *testing.T) {
	const tail = "Abc123456"
	challenge := strings.Repeat("QUJD", 16)
	prefixes := []string{"ABC-DEF", "abc-def", "normal_sn", "../weird:..%", "x\\y/?*<>", "CON.prefix", "CONOUT$.test", "escape%2F", "escape/"}
	var items []Request400
	for _, p := range prefixes {
		items = append(items, Request400{p + tail, challenge})
	}
	_, raw, e := Export400ZIP(items)
	if e != nil {
		t.Fatal(e)
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for i, f := range z.File {
		parts := strings.Split(f.Name, "/")
		if len(parts) != 2 || parts[1] != tail+".xml" || strings.ContainsAny(parts[0], `<>:"/\|?*`) || strings.Contains(parts[0], "..") || reservedFolder400.MatchString(parts[0]) {
			t.Fatalf("unsafe path %q", f.Name)
		}
		if i == 2 && parts[0] != items[i].Serial {
			t.Fatal("ordinary serial changed", f.Name)
		}
		sn, e := url.PathUnescape(parts[0])
		if e != nil || sn != items[i].Serial || seen[strings.ToLower(f.Name)] {
			t.Fatal("unsafe or non-reversible folder", f.Name, e)
		}
		seen[strings.ToLower(f.Name)] = true
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(r)
		r.Close()
		if e != nil || string(body) != challenge+sn {
			t.Fatal("changed body", e)
		}
	}
}
