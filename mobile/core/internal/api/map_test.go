package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"netpulse.mobile/internal/site"
	"os"
	"testing"
)

func TestMapRoutesAndDesktopExport(t *testing.T) {
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	const host = "127.0.0.1:33199"
	server := New(host, "local-field-token", st)
	call := func(method, path string, b []byte, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+"/api/"+path, bytes.NewReader(b))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-NetPulse-Token", "local-field-token")
		w := httptest.NewRecorder()
		server.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: %d: %s", method, path, w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	desktop, e := os.ReadFile("../site/testdata/desktop.netpulse.json")
	if e != nil {
		t.Fatal(e)
	}
	call("POST", "import", desktop, 200)
	var view site.MapView
	if e = json.Unmarshal(call("GET", "map", nil, 200), &view); e != nil || view.Map.CAD == nil || len(view.Map.Pins) != 1 {
		t.Fatal(e, view)
	}
	view.Map.Pins[0].X = .82
	body, e := json.Marshal(site.MapUpdate{Map: &view.Map, Revision: view.Revision})
	if e != nil {
		t.Fatal(e)
	}
	result := call("POST", "map", body, 200)
	var saved site.MapView
	if e = json.Unmarshal(result, &saved); e != nil || saved.Revision == view.Revision {
		t.Fatal(e)
	}
	call("POST", "map", body, http.StatusConflict)
	stat := call("GET", "map/status", nil, 200)
	if bytes.Contains(stat, []byte(`"map"`)) || bytes.Contains(stat, []byte(`"shapes"`)) {
		t.Fatal("status included drawing")
	}
	call("POST", "map/status", nil, 405)
	call("GET", "map/probe", nil, 405)
	stale, _ := json.Marshal(map[string]string{"revision": view.Revision})
	call("POST", "map/probe", stale, 409) // stale revision never touches the network
	out, e := site.Decode(bytes.NewReader(call("GET", "export", nil, 200)))
	if e != nil || out.Map.Pins[0].X != .82 || out.Map.CAD.Shapes[0].Radius != 10 {
		t.Fatal(e)
	}
	// A real camera image commonly exceeds the ordinary small API body limit.
	photo := image.NewRGBA(image.Rect(0, 0, 420, 400))
	rnd := uint32(7)
	for i := 0; i < len(photo.Pix); i += 4 {
		rnd ^= rnd << 13
		rnd ^= rnd >> 17
		rnd ^= rnd << 5
		photo.Pix[i], photo.Pix[i+1], photo.Pix[i+2], photo.Pix[i+3] = byte(rnd), byte(rnd>>8), byte(rnd>>16), 255
	}
	var pngBytes bytes.Buffer
	if e = png.Encode(&pngBytes, photo); e != nil {
		t.Fatal(e)
	}
	m := site.Map{Photo: "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes.Bytes()), Pins: view.Map.Pins}
	body, e = json.Marshal(site.MapUpdate{Map: &m, Revision: saved.Revision})
	if e != nil || len(body) < 128<<10 {
		t.Fatal("expected large field photo", e)
	}
	call("POST", "map", body, 200)
	// Size rejection occurs before decoding the image.
	call("POST", "map", make([]byte, site.Limit+1), http.StatusRequestEntityTooLarge)

}
