// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io"
	"net/url"
	"strings"
	"testing"
)

func Test400VariableSerialAndChallenge(t *testing.T) {
	const tail = "D62346169"
	for _, n := range []int{16, 33, 36, 38, 64} {
		sn := strings.Repeat("S", n-9) + tail
		for _, challenge := range []string{strings.Repeat("QUJD", 16), strings.Repeat("QUJD", 44), strings.Repeat("QUJD", 512), base64.RawStdEncoding.EncodeToString(bytes.Repeat([]byte{0xab}, 50))} {
			req := Request400{sn, challenge}
			wire := wireReply{Result: "success", Text: challenge}
			if got, e := wire.challenge(); e != nil || got != challenge {
				t.Fatal("wire rejected valid material", n, e)
			}
			name, data, e := Export400([]Request400{req}, false)
			if e != nil || name != tail+".xml" || string(data) != challenge+sn {
				t.Fatal(n, name, e)
			}
			_, z, e := Export400([]Request400{req}, true)
			if e != nil {
				t.Fatal(e)
			}
			list, e := zip.NewReader(bytes.NewReader(z), int64(len(z)))
			if e != nil || len(list.File) != 1 || list.File[0].Name != name {
				t.Fatal(n, e)
			}
			f, e := list.File[0].Open()
			if e != nil {
				t.Fatal(e)
			}
			zipped, e := io.ReadAll(f)
			f.Close()
			if e != nil || !bytes.Equal(zipped, data) {
				t.Fatal("ZIP bytes changed", e)
			}
		}
	}
	good := strings.Repeat("QUJD", 20)
	for _, sn := range []string{strings.Repeat("x", 15), strings.Repeat("x", 65), "SPACE PREFIX" + tail, "CODE\x7fBAD" + tail, "前缀设备名称" + tail, "XXXXXXXX-1234#5678"} {
		if _, _, e := (Request400{sn, good}).document(); e == nil {
			t.Fatalf("accepted serial %q", sn)
		}
	}
	for _, q := range []string{strings.Repeat("A", 15), strings.Repeat("A", 2049), good[:50] + "\r\n" + good[50:], " " + good, good + "\t", good + "!", good + "=", strings.Repeat("A", 62) + "B="} {
		if _, _, e := (Request400{strings.Repeat("x", 16), q}).document(); e == nil {
			t.Fatalf("accepted malformed challenge %q", q)
		}
		if _, e := (wireReply{Result: "success", Text: q}).challenge(); e == nil {
			t.Fatal("wire accepted invalid challenge")
		}
	}
}

func Test400EscapedFoldersAreReversibleAndWindowsDistinct(t *testing.T) {
	const tail = "Abc123456"
	challenge := strings.Repeat("QUJD", 16)
	prefixes := []string{"ABC-DEF", "abc-def", "normal_sn", "../weird:..%", "x\\y/?*<>", "CON.prefix", "CONOUT$.test", "escape%2F", "escape/"}
	var items []Request400
	for _, p := range prefixes {
		items = append(items, Request400{p + tail, challenge})
	}
	_, raw, e := Export400(items, true)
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
