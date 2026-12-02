package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"netpulse/internal/lanlink"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinkCurrentSiteAndInboxImport(t *testing.T) {
	root := t.TempDir()
	t.Setenv("NETPULSE_HOME", root)
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(root, "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	a := &App{ctx: ctx, catalog: db, store: db, dataDir: root, siteID: "default"}
	h, e := lanlink.New("127.0.0.1:31234", a.linkDir(), netip.MustParsePrefix("127.0.0.1/24"), nil)
	if e != nil {
		t.Fatal(e)
	}
	a.link.receiver = h
	if name, e := a.PublishLANLink("site", ""); e != nil || name == "" {
		t.Fatal(name, e)
	}
	books, e := a.BranchTrees()
	if e != nil || len(books) == 0 {
		t.Fatal(e)
	}
	if name, e := a.PublishLANLink("playbook", books[0].Name); e != nil || name == "" {
		t.Fatal(name, e)
	}
	send := func(method, path, pin, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, h.Status().Origin+"/netpulse-link/"+path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.2:1234"
		req.Header.Set("X-NetPulse-PIN", pin)
		req.Header.Set("X-NetPulse-Link", token)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		return res
	}
	token := send("POST", "pair", h.Status().PIN, "", "").Body.String()
	var p projectio.Package
	res := send("GET", "site", "", token, "")
	if res.Code != http.StatusOK || json.Unmarshal(res.Body.Bytes(), &p) != nil || p.Project.ID != "default" {
		t.Fatal("current site not published", res.Body)
	}
	incoming := `{"schema":"netpulse.site/1","project":{"name":"手机现场"},"assets":[{"networkKey":"office","Device":{"IP":"192.168.1.17","State":"up"}}],"snapshots":[{"networkKey":"office","ID":"run"}],"graph":{"clearedAt":{"office":"2026-12-01"},"nodes":{"a":{"id":"a","networkKey":"office"}}}}`
	if w := send("PUT", "site", "", token, incoming); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	v, e := a.LANLinkStatus()
	if e != nil || len(v.Received) != 1 || v.Received[0].Kind != "site" {
		t.Fatal(v, e)
	}
	if name, e := a.AcceptLANLink("site"); e != nil || name != "手机现场" {
		t.Fatal(name, e)
	}
	projects, e := a.Projects()
	if e != nil || len(projects) != 2 || a.CurrentProject() != "default" {
		t.Fatal(projects, e)
	}
	for _, p := range projects {
		if p.ID == "default" {
			continue
		}
		dir, _ := storage.SiteDirectory(root, p.ID)
		restored, e := storage.Open(filepath.Join(dir, "history.db"))
		if e != nil {
			t.Fatal(e)
		}
		data, e := projectio.Export(ctx, restored, p)
		restored.Close()
		if e != nil {
			t.Fatal(e)
		}
		b, e := projectio.Decode(data)
		if e != nil || len(b.Assets) != 1 || b.Assets[0].NetworkKey != "office" || len(b.Scans) != 1 || b.Scans[0].NetworkKey != "office" || b.Graph.Nodes["a"].NetworkKey != "office" || len(b.Graph.ClearedAt) != 1 {
			t.Fatal("mobile context was lost", e)
		}
	}
	// A failed re-import or a closed session must never destroy the inbox copy.
	if _, e := os.Stat(filepath.Join(a.linkDir(), lanlink.Name("site"))); e != nil {
		t.Fatal(e)
	}
}
func TestLinkRejectsStaleInterface(t *testing.T) {
	for _, s := range []string{"127.0.0.1/24", "0.0.0.0/0", "192.168.1.10/8", "192.168.1.10/32", "192.168.1.10/24", "[::1]/128"} {
		if _, e := linkPrefix(-42, s); e == nil {
			t.Fatal(s)
		}
	}
}
