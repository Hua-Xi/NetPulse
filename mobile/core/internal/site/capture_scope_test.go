package site

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkedCapture(t *testing.T, s *Store) (string, uint64) {
	t.Helper()
	key, generation := s.CaptureIdentity()
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != 32 || strings.ToLower(key) != key {
		t.Fatalf("unexpected capture scope %q", key)
	}
	return key, generation
}

func TestAnonymousCaptureScopeAcrossEditsRestartsAndImports(t *testing.T) {
	dir := t.TempDir()
	first := Package{Schema: Schema, Project: Project{Name: "未命名现场"}}
	original, _ := json.Marshal(first)
	// Upgrade an existing private file with no local namespace.
	if err := os.WriteFile(filepath.Join(dir, "site.json"), original, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	base, gen := checkedCapture(t, s)
	_, err = s.Update(func(p *Package) error {
		p.Map.Photo = picture(t, "png")
		p.Map.Pins = []Pin{{IP: "192.0.2.11", X: .2, Y: .8}}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if k, g := checkedCapture(t, s); k != base || g != gen {
		t.Fatal("ordinary edit changed identity", k, g)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if k, _ := checkedCapture(t, s); k != base {
		t.Fatal("process restart changed identity")
	}
	other := first
	other.Project.SiteNote = "另一机房"
	if err = s.Import(other); err != nil {
		t.Fatal(err)
	}
	second, gen := checkedCapture(t, s)
	if second == base {
		t.Fatal("distinct anonymous sites share a recording namespace")
	}
	before := s.Export()
	bad := first
	bad.Project.Name = ""
	if err := s.Import(bad); err == nil {
		t.Fatal("invalid import accepted")
	}
	if key, g := checkedCapture(t, s); key != second || g != gen || !bytes.Equal(s.Export(), before) {
		t.Fatal("failed import changed the active site")
	}
	if err := s.Import(first); err != nil {
		t.Fatal(err)
	}
	if key, g := checkedCapture(t, s); key != base || g != gen+1 {
		t.Fatal("reimporting the original did not recover its namespace")
	}
}

func TestPublicSiteCannotChooseOrExportPrivateCaptureScope(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	spoof := strings.Repeat("b", 64)
	p, err := Decode(strings.NewReader(localScopeHeader + spoof + scopeSeparator + `"schema":"netpulse.site/1","project":{"id":"hall/../west","name":"会场","createdAt":"2026-11-29 12:34:00"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Import(p); err != nil {
		t.Fatal(err)
	}
	base, _ := checkedCapture(t, s)
	if base == spoof {
		t.Fatal("import accepted a caller-supplied namespace")
	}
	p.Project.Name = "重新命名"
	if err = s.Import(p); err != nil {
		t.Fatal(err)
	}
	if key, _ := checkedCapture(t, s); key != base {
		t.Fatal("identified package changed namespace after edit")
	}
	if exported := string(s.Export()); strings.Contains(exported, "_netpulseLocal") || strings.Contains(exported, base) || strings.Contains(exported, spoof) {
		t.Fatal("private capture identity escaped to the handover document")
	}
	p.Project.CreatedAt = "2026-11-30 12:34:00"
	if err = s.Import(p); err != nil {
		t.Fatal(err)
	}
	if key, _ := checkedCapture(t, s); key == base {
		t.Fatal("reused project id with a different creation date selected an old site")
	}
}

func TestPrivateMarkerPreservesPublicByteLimit(t *testing.T) {
	raw := `{"schema":"netpulse.site/1","project":{"name":"A"}}`
	padded := raw + strings.Repeat(" ", Limit-len(raw))
	header := localScopeHeader + strings.Repeat("a", 64) + scopeSeparator
	b := header + padded[1:]
	if _, _, err := readCurrent(strings.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := readCurrent(strings.NewReader(b + " ")); err == nil {
		t.Fatal("oversized public payload accepted")
	}
	if _, _, err := readCurrent(strings.NewReader(strings.Replace(b[:len(header)+len(raw)], strings.Repeat("a", 64), strings.Repeat(".", 64), 1))); err == nil {
		t.Fatal("unsafe private namespace accepted")
	}
}

func TestFailedDiskReplacePreservesCaptureIdentity(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	original, generation := checkedCapture(t, s)
	stored := append([]byte(nil), s.Export()...)
	// A directory at the destination makes the final atomic rename fail.
	other := filepath.Join(s.Directory(), "occupied")
	if err := os.Mkdir(other, 0700); err != nil {
		t.Fatal(err)
	}
	s.path = other
	if err := s.Import(Package{Schema: Schema, Project: Project{Name: "另一个现场"}}); err == nil {
		t.Fatal("expected failed replacement")
	}
	if key, g := checkedCapture(t, s); key != original || g != generation || !bytes.Equal(stored, s.Export()) {
		t.Fatal("failed replacement changed the published namespace or payload")
	}
}
