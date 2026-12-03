// SPDX-License-Identifier: GPL-3.0-only
package cameradesk

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"

	"netpulse/internal/cctvprov"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
)

func TestCameraCredentialsAreScopedAndExcludedFromHandoff(t *testing.T) {
	ctx := context.Background()
	open := func() *storage.Store {
		t.Helper()
		db, err := storage.Open(filepath.Join(t.TempDir(), "site.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		return db
	}
	db, otherSite := open(), open()
	camera := cctvprov.Device{IP: "192.168.1.64", MAC: "02-01-02-03-04-05"}
	sameCamera := cctvprov.Device{IP: "192.168.2.64", MAC: "02:01:02:03:04:05"}
	ipOnly := cctvprov.Device{IP: "192.168.1.65"}
	site := Login{User: "site-operator", Password: "site-fixture-secret-1826"}
	individual := Login{User: "camera-operator", Password: "camera-fixture-secret-9243"}

	set := func(dev cctvprov.Device, scope string, login Login) {
		t.Helper()
		if err := SetCredential(ctx, db, dev, scope, login); err != nil {
			t.Fatal(err)
		}
	}
	check := func(dev cctvprov.Device, login, want Login) {
		t.Helper()
		cred, err := Credentials(ctx, db, dev, login)
		if err != nil || cred.User != want.User || cred.Password != want.Password {
			t.Fatalf("incorrect credential selection for %s: %v", dev.IP, err)
		}
	}
	set(camera, ScopeSite, site)
	set(camera, ScopeDevice, individual)
	set(ipOnly, ScopeDevice, individual)
	check(sameCamera, Login{}, individual)
	check(ipOnly, Login{}, individual)
	check(cctvprov.Device{IP: "192.168.1.66"}, Login{}, site)
	check(camera, site, site)
	if _, err := Credentials(ctx, otherSite, camera, Login{}); !errors.Is(err, ErrCredentialsMissing) {
		t.Fatal("credentials escaped the current site")
	}
	state, err := Status(ctx, db, sameCamera)
	if err != nil || !state.Device || !state.Site {
		t.Fatal("missing credential status", err)
	}
	key, err := deviceSlot(camera)
	if err != nil {
		t.Fatal(err)
	}
	for _, login := range []Login{site, individual} {
		for _, checkKey := range []string{siteSlot.Name, key.Name} {
			var cipher []byte
			if err := db.Document(ctx, "vault-cctv", checkKey, &cipher); err != nil ||
				bytes.Contains(cipher, []byte(login.Password)) {
				t.Fatal("missing or unencrypted vault entry", err)
			}
		}
	}
	blob, err := projectio.Export(ctx, db, storage.Project{ID: "fixture", Name: "camera-site"})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{site.User, individual.User, site.Password, individual.Password, siteSlot.Name, key.Name} {
		if bytes.Contains(blob, []byte(value)) {
			t.Fatal("camera credential data escaped in the handoff")
		}
	}
	if err := projectio.CheckVault(ctx, db, []byte(site.Password)); err == nil {
		t.Fatal("handoff guard missed the default password")
	}
	if err := ClearCredential(ctx, db, sameCamera, ScopeDevice); err != nil {
		t.Fatal(err)
	}
	check(camera, Login{}, site)
	check(ipOnly, Login{}, individual)
	if err := ClearCredential(ctx, db, camera, ScopeSite); err != nil {
		t.Fatal(err)
	}
	if _, err := Credentials(ctx, db, camera, Login{}); !errors.Is(err, ErrCredentialsMissing) {
		t.Fatal("cleared credential remained active")
	}
}
