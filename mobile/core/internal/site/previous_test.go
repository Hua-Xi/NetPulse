// SPDX-License-Identifier: GPL-3.0-only
package site

import (
	"bytes"
	"netpulse.mobile/internal/rectify"
	"os"
	"path/filepath"
	"testing"
)

func TestSiteSwitchRestoresPrivateChecklistAndRejectsStaleWrites(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	p, e := s.Update(func(p *Package) error { p.Project.Name = "北区"; return nil })
	if e != nil {
		t.Fatal(e)
	}
	v, e := s.Previous()
	if e != nil || v.Available || v.Revision == "" {
		t.Fatal(v, e)
	}
	board, e := s.Rectifications()
	if e != nil {
		t.Fatal(e)
	}
	edit := rectify.Edit{Revision: board.Revision, Item: rectify.Item{Place: "东门", Issue: "画面闪烁", Stage: "open"}}
	items, e := s.ChangeRectification(edit)
	if e != nil || len(items.Items) != 1 {
		t.Fatal(e)
	}
	edit.Revision = items.Revision
	public := s.Export()
	if bytes.Contains(public, []byte("东门")) || bytes.Contains(public, []byte("LocalCaptureScope")) {
		t.Fatal("local issue or scope leaked")
	}
	next, e := s.SwitchProject(v.Revision, "new", "南区")
	if e != nil || next.Name != "南区" || next.ID == p.ID {
		t.Fatal(next, e)
	}
	if _, e = s.ChangeRectification(edit); e == nil {
		t.Fatal("allowed stale save")
	}
	if _, e = s.SwitchProject(v.Revision, "restore", ""); e == nil {
		t.Fatal("stale restore")
	}
	if b, e := s.Rectifications(); e != nil || len(b.Items) != 0 {
		t.Fatal("mixed sites", e)
	}
	s, e = Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.Previous()
	if e != nil || !v.Available || v.Name != "北区" {
		t.Fatal(v, e)
	}
	old, e := s.SwitchProject(v.Revision, "restore", "")
	if e != nil || old.Name != "北区" || !bytes.Equal(s.Export(), public) {
		t.Fatal(old, e)
	}
	if b, e := s.Rectifications(); e != nil || len(b.Items) != 1 || b.Items[0].Place != "东门" {
		t.Fatal(b, e)
	}
	v, e = s.Previous()
	if e != nil || v.Name != "南区" {
		t.Fatal("restore should be reversible", v, e)
	}
	if _, e = s.SwitchProject(v.Revision, "new", "   "); e == nil {
		t.Fatal("blank name")
	}
	if current, e := s.Previous(); e != nil || current != v {
		t.Fatal("lost backup on failure", current, e)
	}
	for _, path := range []string{s.previousPath(), s.boardPath(), s.path} {
		st, e := os.Stat(path)
		if e != nil || st.Mode().Perm()&0077 != 0 {
			t.Fatal("not private", e)
		}
	}
}
func TestInvalidImportOrBackupDoesNotReplaceCurrent(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	original := s.Export()
	p, _ := s.Snapshot()
	p.Project.Name = "机房"
	p.Project.SiteNote = "token: sample-only"
	if e = s.Import(p); e == nil {
		t.Fatal("credential accepted")
	}
	if v, e := s.Previous(); e != nil || v.Available || !bytes.Equal(s.Export(), original) {
		t.Fatal(v, e)
	}
	p.Project.SiteNote = ""
	if e = os.Mkdir(s.previousPath(), 0700); e != nil {
		t.Fatal(e)
	}
	if e = s.Import(p); e == nil || !bytes.Equal(s.Export(), original) {
		t.Fatal("unprotected import")
	}
	if e = os.Remove(s.previousPath()); e != nil {
		t.Fatal(e)
	}
	if e = s.Import(p); e != nil {
		t.Fatal(e)
	}
	before := s.Export()
	v, e := s.Previous()
	if e != nil || v.Name != "未命名现场" {
		t.Fatal(v, e)
	}
	if e = os.WriteFile(s.previousPath(), []byte("damaged"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SwitchProject(v.Revision, "restore", ""); e == nil || !bytes.Equal(before, s.Export()) {
		t.Fatal("corrupt backup restored")
	}
	if e = os.WriteFile(s.boardPath(), []byte("bad"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Rectifications(); e == nil {
		t.Fatal("corrupt checklist was treated as empty")
	}
	if files, _ := filepath.Glob(filepath.Join(s.Directory(), ".site-*")); len(files) > 0 {
		t.Fatal(files)
	}
}
