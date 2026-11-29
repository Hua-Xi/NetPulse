package storage

import (
	"context"
	"path/filepath"
	"testing"
)

func TestPortableTargetBookmarksPersistUpdateAndDelete(t *testing.T) {
	ctx := context.Background()
	db := filepath.Join(t.TempDir(), "history.db")
	s, e := Open(db)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SetTargetBookmark(ctx, "192.168.0.1", "机房主路由", true); e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(db)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	a, e := s.TargetBookmarks(ctx)
	if e != nil || len(a) != 1 || a[0].Note != "机房主路由" {
		t.Fatalf("%+v %v", a, e)
	}
	if e = s.SetTargetBookmark(ctx, a[0].Target, "新机房", true); e != nil {
		t.Fatal(e)
	}
	a, e = s.TargetBookmarks(ctx)
	if e != nil || len(a) != 1 || a[0].Note != "新机房" {
		t.Fatalf("%+v %v", a, e)
	}
	if e = s.SetTargetBookmark(ctx, "https://user:pass@example.org/?key=hidden", "", true); e == nil {
		t.Fatal("accepted sensitive URL")
	}
	if e = s.SetTargetBookmark(ctx, a[0].Target, "", false); e != nil {
		t.Fatal(e)
	}
	if a, e = s.TargetBookmarks(ctx); e != nil || len(a) != 0 {
		t.Fatalf("%+v %v", a, e)
	}
}
