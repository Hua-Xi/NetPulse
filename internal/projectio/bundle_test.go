package projectio

import (
	"bytes"
	"context"
	"io"
	"netpulse/internal/playbook"
	"netpulse/internal/scanner"
	"netpulse/internal/storage"
	"netpulse/internal/topology"
	"netpulse/internal/vault"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsolatedTransfer(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	s, e := storage.Open(filepath.Join(root, "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	p, e := s.Project(ctx, "default")
	if e != nil || p.Name != "默认现场" {
		t.Fatal(p, e)
	}
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(s.SetTargetBookmark(ctx, "192.0.2.1", "网关", true))
	must(s.PutDocument(ctx, "topology", "graph", topology.Graph{Nodes: map[string]topology.Node{"a": {ID: "a", IP: "192.0.2.1"}}}))
	cad := topology.Map{CAD: &topology.Drawing{Shapes: []topology.Shape{{Kind: "circle", Layer: "一层", Radius: 10, Points: []topology.Vertex{{X: 1, Y: 2}}}}, Hidden: []string{"一层"}}, Pins: []topology.Pin{{IP: "127.0.0.1", X: .2, Y: .3}}}
	must(s.PutDocument(ctx, "topology", "map", cad))
	slot := vault.Slot{Namespace: "snmp", Name: "sw1"}
	must(slot.Put(ctx, s, []byte("private-example-value")))
	sshSlot := vault.Slot{Namespace: "ssh", Name: "fixture-switch"}
	must(sshSlot.Put(ctx, s, []byte("ssh-fixture-password")))
	if CheckVault(ctx, s, []byte("ssh-fixture-password")) == nil {
		t.Fatal("SSH password in note accepted")
	}
	made := scanner.Report{ID: "sample", Time: "2026-11-29T00:00:00Z", Source: "local", Hosts: []scanner.Host{{Address: "192.0.2.1", State: "up", Services: []scanner.Service{{Port: 443, Protocol: "tcp", State: "open", Title: "private-example-value"}}}}}
	must(s.SaveScan(ctx, made))
	must(playbook.Save(ctx, s, playbook.Book{Name: "现场检查", Steps: []string{"health", "radar"}}))
	b, e := Export(ctx, s, p)
	must(e)
	must(CheckVault(ctx, s, b))
	for _, bad := range []string{"private-example-value", "vault-", "Cipher", "ssh-fixture-password", "fixture-switch"} {
		if bytes.Contains(b, []byte(bad)) {
			t.Fatal("secret in bundle")
		}
	}
	if CheckVault(ctx, s, []byte("private-example-value")) == nil {
		t.Fatal("secret match accepted")
	}
	q, e := Import(ctx, s, root, bytes.NewReader(b))
	must(e)
	if q.ID == p.ID {
		t.Fatal("reused original ID")
	}
	dir, _ := storage.SiteDirectory(root, q.ID)
	second, e := storage.Open(filepath.Join(dir, "history.db"))
	must(e)
	defer second.Close()
	books, errBooks := playbook.Custom(ctx, second)
	if errBooks != nil || len(books) != 1 || books[0].Steps[1] != "radar" {
		t.Fatal(books, errBooks)
	}
	var restored topology.Map
	must(second.Document(ctx, "topology", "map", &restored))
	if restored.CAD == nil || len(restored.CAD.Hidden) != 1 || len(restored.Pins) != 1 {
		t.Fatal(restored)
	}
	rows, e := second.TargetBookmarks(ctx)
	must(e)
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	must(second.SetTargetBookmark(ctx, rows[0].Target, "", false))
	orig, e := s.TargetBookmarks(ctx)
	must(e)
	if len(orig) != 1 {
		t.Fatal("project crossed")
	}
	if _, e = second.Scan(ctx, "sample"); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{`{"schema":"bad"}`, `{"schema":"netpulse.site/1","vault":{}}`, string(b) + " {}"} {
		if _, e = Import(ctx, s, root, strings.NewReader(raw)); e == nil {
			t.Fatal("malformed bundle accepted")
		}
	}
	list, e := s.Projects(ctx)
	must(e)
	if len(list) != 2 {
		t.Fatal("orphaned project")
	}
}

func TestLegacyAndCurrentKeyInNotesBlocksExport(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p, e := db.Project(ctx, "default")
	if e != nil {
		t.Fatal(e)
	}
	const key = "a-credential-from-before-upgrade"
	b, e := vault.Seal([]byte(key))
	if e != nil {
		t.Fatal(e)
	}
	if e = db.PutDocument(ctx, "ai-preset", "legacy", struct{ Cipher []byte }{b}); e != nil {
		t.Fatal(e)
	}
	p.SiteNote = key
	leak, e := Export(ctx, db, p)
	if e == nil || len(leak) > 0 {
		t.Fatal("shared legacy key")
	}
}

func TestBundleBoundsAndGraphCycles(t *testing.T) {
	for _, g := range []topology.Graph{{Nodes: map[string]topology.Node{"a": {ID: "a", Parent: "b"}, "b": {ID: "b", Parent: "a"}}}, {Nodes: map[string]topology.Node{"a": {ID: "a", Parent: "missing"}}}} {
		if validateGraph(g) == nil {
			t.Fatal("broken parent relationship accepted")
		}
	}
	ctx := context.Background()
	if _, e := Import(ctx, nil, t.TempDir(), io.LimitReader(zeros{}, MaxBytes+1)); e == nil || !strings.Contains(e.Error(), "16 MiB") {
		t.Fatal(e)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
