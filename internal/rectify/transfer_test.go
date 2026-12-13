// SPDX-License-Identifier: GPL-3.0-only
package rectify

import (
	"strings"
	"testing"
)

func TestHandoverRoundtripAndConflict(t *testing.T) {
	empty := New("phone", nil)
	one, e := empty.Apply(Edit{Revision: empty.Revision, Item: Item{Place: "东门", Issue: "图像闪烁", Stage: "open"}})
	if e != nil {
		t.Fatal(e)
	}
	phone := New("phone", one)
	file, e := phone.Export("甲站", phone.Revision)
	if e != nil || strings.Contains(file, phone.Revision) {
		t.Fatal("bad payload", e)
	}
	desktop := New("desktop", nil)
	p, e := desktop.Preview(desktop.Revision, file)
	if e != nil || len(p.Added) != 1 || p.Site != "甲站" {
		t.Fatal(p, e)
	}
	rows, e := desktop.Apply(Edit{Revision: desktop.Revision, Transfer: file})
	if e != nil || rows[0] != one[0] {
		t.Fatal(rows, e)
	}
	desktop = New("desktop", rows)
	p, e = desktop.Preview(desktop.Revision, file)
	if e != nil || len(p.Added) != 0 || p.Repeated != 1 {
		t.Fatal(p, e)
	}
	item := one[0]
	item.Proof = "复测通过，连续观察十分钟"
	item.Stage = "done"
	updated, e := phone.Apply(Edit{Revision: phone.Revision, Item: item})
	if e != nil {
		t.Fatal(e)
	}
	phone = New("phone", updated)
	latest, e := phone.Export("甲站", phone.Revision)
	if e != nil {
		t.Fatal(e)
	}
	p, e = desktop.Preview(desktop.Revision, latest)
	if e != nil || len(p.Conflicts) != 1 || len(p.Added) != 0 {
		t.Fatal(p, e)
	}
	edit := Edit{Revision: desktop.Revision, Transfer: latest}
	out, e := desktop.Apply(edit)
	if e != nil || out[0].Stage != "open" {
		t.Fatal("implicit overwrite", e)
	}
	edit.Replace = []string{"unknown"}
	if _, e = desktop.Apply(edit); e == nil {
		t.Fatal("unexpected replacement")
	}
	edit.Replace = []string{item.ID}
	out, e = desktop.Apply(edit)
	if e != nil || out[0].Stage != "done" {
		t.Fatal(out, e)
	}
	if _, e = New("new", nil).Apply(edit); e == nil {
		t.Fatal("old revision")
	}
	for _, raw := range []string{file + "{}", strings.Replace(file, "open", "done", 1), strings.Replace(file, "图像闪烁", "token=fixture", 1), strings.Repeat("0", MaxFile+1)} {
		if _, e = ParseFile(raw); e == nil {
			t.Fatal("malformed import accepted")
		}
	}
}
