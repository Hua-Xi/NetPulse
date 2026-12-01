package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/lanlink"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestMaterialRequestBoundToTheCatalogSession(t *testing.T) {
	const adapter = "bench0"
	const source = "10.1.2.5"
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := New("localhost", "local", st)
	defer s.Close()
	if e = s.net.SetNative(network.Links{Interfaces: []network.Interface{{Name: adapter, IP: source, Prefix: 24, NetworkID: "field", Transport: "ethernet"}}}); e != nil {
		t.Fatal(e)
	}
	raw := []byte("<Official>sample</Official>")
	digest := sha256.Sum256(raw)
	item := lanlink.Material{Kind: "xml", Name: "fixture.xml", Size: len(raw), MediaType: "application/xml", SHA256: hex.EncodeToString(digest[:]), ETag: "\"" + strings.Repeat("e", 64) + "\"", Vendor: "hikvision", Source: "operator-selected"}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/netpulse-link/pair":
			w.Write([]byte(strings.Repeat("a", 64)))
		case "/netpulse-link/recovery/xml":
			s.peer.clear() // changed while the authorized HTTP response is in flight
			w.Header().Set("Content-Type", item.MediaType)
			w.Header().Set("ETag", item.ETag)
			w.Write(raw)
		default:
			w.WriteHeader(404)
		}
	}))
	defer ts.Close()
	c, e := lanlink.Pair(context.Background(), ts.URL, "012345", netip.MustParsePrefix("127.0.0.2/8"))
	if e != nil {
		t.Fatal(e)
	}
	key, e := s.peerKey(adapter, source)
	if e != nil {
		t.Fatal(e)
	}
	s.peer.session = pairedSession{key: key, id: "fixture", client: c, expires: time.Now().Add(time.Minute)}
	for _, session := range []string{"old", "fixture"} {
		b, _ := json.Marshal(map[string]any{"adapter": adapter, "source": source, "item": item, "session": session})
		req := httptest.NewRequest("POST", "/api/link/recovery/xml", bytes.NewReader(b))
		out, e := s.recovery(req, "xml")
		if e == nil || out != nil {
			t.Fatal("disclosed old material")
		}
	}
}
