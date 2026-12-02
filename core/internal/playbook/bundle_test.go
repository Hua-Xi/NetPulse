// SPDX-License-Identifier: GPL-3.0-only
package playbook

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"testing"
)

func TestMixedPlaybookImport(t *testing.T) {
	trees, err := BuiltinTrees()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(trees[0])
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for _, entry := range []struct {
		name string
		data []byte
	}{
		{"share/README.md", []byte("ignore")}, {"share/trees/one.netpulse-playbook.json", raw},
		{"share/bad.json", []byte("{}")}, {"large.json", bytes.Repeat([]byte(" "), MaxTreeBytes+1)},
	} {
		w, e := archive.Create(entry.name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(entry.data); e != nil {
			t.Fatal(e)
		}
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	count := 0
	issues, err := VisitImport([]ImportFile{{"plain.json", raw}, {"bundle.ZIP", buf.Bytes()}, {"bad.zip", nil}}, func(_ string, b []byte) error {
		_, e := ParseTree(b)
		if e == nil {
			count++
		}
		return e
	})
	if err != nil || count != 2 || len(issues) != 3 {
		t.Fatalf("count=%d issues=%v err=%v", count, issues, err)
	}
	if _, err = VisitImport(make([]ImportFile, MaxBundleFiles+1), nil); err == nil {
		t.Fatal("accepted oversized selection")
	}
	if _, err = VisitImport([]ImportFile{{"large.zip", make([]byte, MaxBundleBytes+1)}}, nil); err == nil {
		t.Fatal("accepted oversized ZIP")
	}
}
