package cameradesk

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/cctvprov"
	"netpulse/internal/ipam"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestConfirmationReceiptsAndVaultIsolation(t *testing.T) {
	ctx := context.Background()
	var writes atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cgi-bin/configManager.cgi" {
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		if u, p, ok := r.BasicAuth(); !ok || u != "operator" || p != "unique-test-secret" {
			w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
			w.WriteHeader(401)
			return
		}
		writes.Add(1)
		w.Write([]byte("OK"))
	}))
	defer s.Close()
	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	dev := cctvprov.Device{IP: "127.0.0.1", Vendor: "dahua", BaseURL: s.URL}
	l := Login{User: "operator", Password: "unique-test-secret", Remember: true}
	var d Desk
	p, err := d.Prepare(ctx, db, []cctvprov.Device{dev}, cctvprov.Change{Name: "南门"}, Login{})
	if err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 0 || len(p.Rows) != 1 {
		t.Fatal("preview wrote to device")
	}
	if _, err = d.Apply(ctx, db, "wrong", l); err == nil {
		t.Fatal("invalid ticket accepted")
	}
	rows, err := d.Apply(ctx, db, p.Ticket, l)
	if err != nil || len(rows) != 1 || !rows[0].OK {
		t.Fatalf("apply: %v %+v", err, rows)
	}
	if _, err = d.Apply(ctx, db, p.Ticket, l); err == nil || writes.Load() != 1 {
		t.Fatal("ticket reused")
	}
	rec, err := Receipts(ctx, db)
	if err != nil || len(rec) != 1 || rec[0].Result.IP != dev.IP {
		t.Fatal(rec, err)
	}
	cred, err := Credentials(ctx, db, dev, Login{})
	if err != nil || cred.Password != l.Password {
		t.Fatal("cannot use saved credentials")
	}
	other := dev
	other.BaseURL = "http://127.0.0.1:65534"
	if _, err := Credentials(ctx, db, other, Login{}); err == nil {
		t.Fatal("credentials crossed authorities")
	}
	cipher, err := slot(dev, dev.IP).Cipher(ctx, db)
	if err != nil || len(cipher) == 0 || bytes.Contains(cipher, []byte(l.Password)) {
		t.Fatal("unsafe disk payload")
	}
	blob, err := projectio.Export(ctx, db, storage.Project{ID: "default", Name: "test"})
	if err != nil || bytes.Contains(blob, []byte(l.Password)) || bytes.Contains(blob, []byte("vault-cctv")) {
		t.Fatal("unsafe handoff", err)
	}
	other.BaseURL = "http://192.0.2.1"
	if _, err := Credentials(ctx, db, other, l); err == nil {
		t.Fatal("unsafe target")
	}
	p, err = d.Prepare(ctx, db, []cctvprov.Device{dev}, cctvprov.Change{Name: "test"}, Login{})
	if err != nil {
		t.Fatal(err)
	}
	d.current.expires = time.Now().Add(-time.Second)
	if _, err := d.Apply(ctx, db, p.Ticket, l); err == nil {
		t.Fatal("expired preview executed")
	}
}

func TestIPAMCheckedAgainAtExecution(t *testing.T) {
	ctx := context.Background()
	db, err := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var desk Desk
	p, err := desk.Prepare(ctx, db, []cctvprov.Device{{IP: "192.0.2.12", Vendor: "onvif"}}, cctvprov.Change{StartIP: "192.0.2.110", Mask: "255.255.255.0"}, Login{})
	if err != nil {
		t.Fatal(err)
	}
	if err = ipam.Save(ctx, db, ipam.Note{IP: "192.0.2.110", Reserved: true}); err != nil {
		t.Fatal(err)
	}
	_, err = desk.Apply(ctx, db, p.Ticket, Login{})
	if err == nil || !strings.Contains(err.Error(), "占用") {
		t.Fatalf("new reservation ignored: %v", err)
	}
}

func TestRebootNeedsSeparateConfirmation(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var desk Desk
	p, err := desk.Prepare(context.Background(), db, []cctvprov.Device{{IP: "192.0.2.17", Vendor: "onvif"}}, cctvprov.Change{Reboot: true}, Login{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = desk.Apply(context.Background(), db, p.Ticket, Login{}); err == nil {
		t.Fatal("reboot without explicit confirmation")
	}
	if desk.current == nil || desk.applying {
		t.Fatal("unconfirmed plan consumed")
	}
}
