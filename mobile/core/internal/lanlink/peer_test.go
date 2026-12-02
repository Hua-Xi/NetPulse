package lanlink

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestClientDelegatesOnlyTwoReadOnlyActions(t *testing.T) {
	calls := 0
	token := strings.Repeat("a", 64)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/netpulse-link/pair" {
			if r.Header.Get("X-NetPulse-PIN") != "002104" || r.Method != "POST" {
				t.Error(r)
			}
			io.WriteString(w, token)
			return
		}
		if r.Header.Get("X-NetPulse-Link") != token || r.URL.RawQuery != "" || r.Header.Get("Origin") != "" {
			t.Error(r)
		}
		switch r.URL.Path {
		case "/netpulse-link/capabilities":
			io.WriteString(w, `{"probe":true,"actions":["dhcp_rogue","radar"]}`)
		case "/netpulse-link/probe":
			raw, _ := io.ReadAll(r.Body)
			if string(raw) != `{"action":"radar","seconds":5}` || r.Method != "POST" {
				t.Error(string(raw))
			}
			calls++
			io.WriteString(w, `{"action":"radar","report":{"state":"complete","frames":17},"observation":{"status":"green","evidence":"观察帧：17"}}`)
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	c, e := Pair(context.Background(), srv.URL, "002104", netip.MustParsePrefix("127.0.0.2/24"))
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	caps, e := c.Capabilities(context.Background())
	if e != nil || !caps.Probe || len(caps.Actions) != 2 {
		t.Fatal(caps, e)
	}
	r, e := c.Probe(context.Background(), "radar", 5)
	if e != nil || r.Report.Frames != 17 || r.Observation.Status != "green" {
		t.Fatal(r, e)
	}
	if _, e = c.Probe(context.Background(), "write", 5); e == nil {
		t.Fatal("unknown operation")
	}
	if _, e = c.Probe(context.Background(), "radar", 15); e == nil {
		t.Fatal("unbounded duration")
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}
