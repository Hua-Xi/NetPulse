package lanlink

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadOperatorSelectedMaterial(t *testing.T) {
	raw := []byte("\xef\xbb\xbf<?xml version=\"1.0\"?><Official>one</Official>\r\n")
	sum := sha256.Sum256(raw)
	entry := Material{Kind: "xml", Name: "selected.xml", MediaType: "application/xml", Size: len(raw), Source: "operator-selected", Vendor: "hikvision", SHA256: hex.EncodeToString(sum[:]), ETag: "\"" + strings.Repeat("f", 64) + "\""}
	for _, test := range []struct {
		name   string
		status int
		etag   string
		body   []byte
		ok     bool
	}{
		{"original", 200, entry.ETag, raw, true},
		{"same length different body", 200, entry.ETag, bytes.ReplaceAll(raw, []byte("one"), []byte("two")), false},
		{"same file new sharing", 200, "\"" + strings.Repeat("c", 64) + "\"", raw, false},
		{"no response ETag", 200, "", raw, false}, {"replaced", 412, "", nil, false}, {"not pinned", 428, "", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("X-NetPulse-Link") != "test" {
					t.Error("invalid method/session")
					w.WriteHeader(403)
					return
				}
				switch r.URL.Path {
				case "/netpulse-link/recovery":
					w.Header().Set("Content-Type", "application/json")
					json.NewEncoder(w).Encode(MaterialList{[]Material{entry}})
				case "/netpulse-link/recovery/xml":
					if r.Header.Get("If-Match") != entry.ETag {
						t.Error("missing conditional GET")
						w.WriteHeader(428)
						return
					}
					w.Header().Set("Content-Type", "application/xml")
					w.Header().Set("ETag", test.etag)
					w.WriteHeader(test.status)
					w.Write(test.body)
				default:
					w.WriteHeader(404)
				}
			}))
			defer ts.Close()
			c := &Client{endpoint: ts.URL + "/netpulse-link/", token: "test", http: ts.Client()}
			ctx := context.Background()
			list, e := c.RecoveryList(ctx)
			if e != nil || len(list.Documents) != 1 || list.Documents[0] != entry {
				t.Fatal(list, e)
			}
			got, typ, e := c.RecoveryFile(ctx, list.Documents[0])
			if test.ok {
				if e != nil || typ != "application/xml" || !bytes.Equal(got, raw) {
					t.Fatal(typ, e)
				}
			} else if e == nil || got != nil {
				t.Fatal("stale file accepted")
			}
		})
	}
	bad := entry
	bad.Kind = "../secret"
	if bad.valid() {
		t.Fatal("unlisted path")
	}
	bad = entry
	bad.ETag = entry.SHA256
	if bad.valid() {
		t.Fatal("unquoted etag")
	}
}
