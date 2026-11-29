package main

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"netpulse/internal/storage"
	"netpulse/internal/vault"
)

func TestEncryptedSwitchBackupPairing(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	app := App{ctx: context.Background(), store: db}
	store := func(c string) error {
		enc, e := vault.Seal([]byte(c))
		if e != nil {
			t.Fatal(e)
		}
		return importConfig(app.ctx, db, "cisco", bytes.NewReader(enc))
	}
	for _, cfg := range []string{"hostname north\npassword hiddenpw\nvlan 2", "hostname north\npassword changedpw\nvlan 3", "hostname south\nvlan 10"} {
		if err := store(cfg); err != nil {
			t.Fatal(err)
		}
	}
	if err := store("vlan 2"); err == nil {
		t.Fatal("import without identity")
	}
	if err := importConfig(app.ctx, db, "cisco", strings.NewReader("plaintext")); err == nil {
		t.Fatal("accepted unsealed input")
	}
	rows, err := app.ConfigBackups()
	if err != nil || len(rows) != 3 {
		t.Fatalf("list: %v, %d", err, len(rows))
	}
	var pair []string
	other := ""
	for _, row := range rows {
		if strings.HasSuffix(row.Device, "north") {
			pair = append(pair, row.ID)
		} else {
			other = row.ID
		}
	}
	if len(pair) != 2 || other == "" {
		t.Fatal(rows)
	}
	diff, err := app.CompareConfigs(pair[1], pair[0])
	if err != nil || diff.Added != 2 || diff.Removed != 2 {
		t.Fatalf("%+v, %v", diff, err)
	}
	out, _ := json.Marshal(diff)
	if bytes.Contains(out, []byte("hiddenpw")) || bytes.Contains(out, []byte("changedpw")) {
		t.Fatal("credential in diff")
	}
	if _, err = app.CompareConfigs(pair[0], other); err == nil {
		t.Fatal("compared different devices")
	}
	if snapshotPeer("COM1", "vlan 1") != "" || snapshotPeer("COM1", "sysname lab") != "COM1 / lab" || snapshotPeer("company.example", "") != "company.example" {
		t.Fatal("serial identity")
	}
}
func TestAcceptanceFingerprintCoversPrintedFields(t *testing.T) {
	v := Acceptance{Project: "工地", Note: "签收", Columns: []string{"点位"}, Rows: [][]string{{"一层"}}}
	h, err := acceptanceDigest(v)
	if err != nil || len(h) != 64 {
		t.Fatal(h, err)
	}
	b, err := renderAcceptance(v)
	if err != nil || !bytes.Contains(b, []byte(h)) {
		t.Fatal("footer digest", err)
	}
	v.Rows[0][0] = "二层"
	newHash, _ := acceptanceDigest(v)
	if newHash == h {
		t.Fatal("row modification did not change fingerprint")
	}
}
