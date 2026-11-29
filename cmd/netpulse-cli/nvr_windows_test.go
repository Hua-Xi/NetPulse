package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/nvr"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func TestNVRCLIUsesSelectedProjectVault(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	const pass = "local-test-credential"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if !ok || u != "installer" || p != pass {
			w.Header().Set("WWW-Authenticate", `Basic realm="recorder"`)
			w.WriteHeader(401)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/status") {
			fmt.Fprint(w, "<List><InputProxyChannelStatus><id>3</id><online>false</online><chanDetectResult>offline</chanDetectResult></InputProxyChannelStatus></List>")
		} else {
			fmt.Fprint(w, "<List><hdd><id>1</id><capacity>2048</capacity><status>ok</status></hdd></List>")
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(homeDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	d := cctvprov.Device{IP: "127.0.0.1", Vendor: "hikvision", BaseURL: srv.URL}
	if e := cameradesk.Remember(ctx, db, d, d.IP, "installer", pass); e != nil {
		t.Fatal(e)
	}
	if e := db.PutDocument(ctx, "nvr-vendor", d.IP, d.Vendor); e != nil {
		t.Fatal(e)
	}
	db.Close()
	var b bytes.Buffer
	if e := run([]string{"nvr", "-target", d.IP, "-base", srv.URL}, &b, io.Discard); e != nil {
		t.Fatal(e)
	}
	var v nvr.Report
	if e := json.Unmarshal(b.Bytes(), &v); e != nil || len(v.Channels) != 1 || len(v.Disks) != 1 || v.Disks[0].CoverageDays != nil || strings.Contains(b.String(), pass) {
		t.Fatal("invalid NVR report", e)
	}
}
