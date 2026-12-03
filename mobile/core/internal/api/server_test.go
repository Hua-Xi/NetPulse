package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"netpulse.mobile/internal/site"
	"strings"
	"testing"
)

func TestLocalBoundary(t *testing.T) {
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	const host = "127.0.0.1:12345"
	s := New(host, "fixture", st)
	for _, tc := range []struct {
		method, path, authority, token, origin, ref, body string
		status                                            int
	}{
		{"GET", "/health", host, "", "", "", "", 200},
		{"GET", "/api/project", host, "", "", "", "", 403},
		{"GET", "/api/project", "example.test", "fixture", "", "", "", 403},
		{"GET", "/api/project", host, "fixture", "null", "", "", 403},
		{"GET", "/api/project", host, "fixture", "http://elsewhere", "", "", 403},
		{"GET", "/api/project", host, "fixture", "", "http://elsewhere/x", "", 403},
		{"POST", "/api/reservation", host, "fixture", "", "", `{"ip":"10.0.0.7"}`, 403},
		{"POST", "/api/reservation", host, "fixture", "", "http://" + host + "/app", `{"ip":"10.0.0.7","reserved":true}`, 200},
		{"POST", "/api/project", host, "fixture", "http://" + host, "", `{"name":"工地"}`, 200},
		{"POST", "/api/project", host, "fixture", "http://" + host, "", `{"name":"A"} {}`, 400},
		{"POST", "/api/translate", host, "fixture", "http://" + host, "", strings.Repeat("a", 129<<10), 413},
		{"POST", "/api/cctv/snapshot", host, "", "http://" + host, "", "{}", 403},
		{"POST", "/api/cctv/sadp-recovery", host, "", "http://" + host, "", "{}", 403},
		{"POST", "/api/cctv/sadp-recovery", host, "fixture", "http://elsewhere", "", "{}", 403},
		{"GET", "/api/cctv/sadp-recovery", host, "fixture", "", "", "", 405},
		{"POST", "/api/cctv/sadp-recovery", host, "fixture", "http://" + host, "", "{}", 400},
		{"POST", "/api/discover", host, "fixture", "http://" + host, "", `{"adapter":"absent","ip":"192.0.2.10"}`, 400},
		{"POST", "/api/switch/open", host, "fixture", "http://elsewhere", "", "{}", 403},
		{"GET", "/api/switch/open", host, "fixture", "", "", "", 405},
		{"GET", "/api/cctv/rtsp-tips", host, "fixture", "", "", "", 200},
		{"POST", "/api/cctv/rtsp-tips", host, "fixture", "http://" + host, "", "{}", 405},
		{"GET", "/api/ipam?cidr=10.0.0.0/24", host, "fixture", "", "", "", 200},
	} {
		t.Run(tc.method+tc.path+tc.origin, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "http://"+tc.authority+tc.path, strings.NewReader(tc.body))
			r.Header.Set("X-NetPulse-Token", tc.token)
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.ref != "" {
				r.Header.Set("Referer", tc.ref)
			}
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.status {
				t.Fatalf("status=%d body=%s", w.Code, w.Body)
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("unexpected CORS")
			}
		})
	}
}
func TestExportImportRoutes(t *testing.T) {
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	const host = "127.0.0.1:3456"
	s := New(host, "key", st)
	call := func(method, path string, body []byte) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "http://"+host+"/api/"+path, bytes.NewReader(body))
		r.Header.Set("Origin", "http://"+host)
		r.Header.Set("X-NetPulse-Token", "key")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	call("POST", "import", []byte(`{"schema":"netpulse.site/1","project":{"name":"工程宝","password":"secret-value"},"assets":[{"Device":{"IP":"192.0.2.2","token":"secret-value"}}]}`))
	out := call("GET", "export", nil)
	if bytes.Contains(out, []byte("secret-value")) {
		t.Fatal("credentials escaped")
	}
	var v site.Package
	if json.Unmarshal(out, &v) != nil || len(v.Assets) != 1 || v.Project.Name != "工程宝" {
		t.Fatal(string(out))
	}
}

func TestMobileToolRoutesRequireLocalToken(t *testing.T) {
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:12345"
	s := New(host, "fixture", st)
	defer s.Close()
	for _, route := range []string{"activities", "assist/catalog", "assist/ask", "assist/xlsx", "measure/status", "measure/records", "measure/ghost-start", "fabric/state", "fabric/poe-apply", "fieldtools/share/file", "fieldtools/share/start"} {
		for _, token := range []string{"", "wrong"} {
			r := httptest.NewRequest("POST", "http://"+host+"/api/"+route, strings.NewReader("{}"))
			r.Header.Set("Origin", "http://"+host)
			r.Header.Set("X-NetPulse-Token", token)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != 403 {
				t.Fatalf("%s status %d", route, w.Code)
			}
		}
	}
}

func TestBatchActivityDetailsAndKeepaliveAgree(t *testing.T) {
	st, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:12345"
	s := New(host, "fixture", st)
	defer s.Close()
	get := func(path string, out any) {
		t.Helper()
		req := httptest.NewRequest("GET", "http://"+host+"/api/activities"+path, nil)
		req.Header.Set("X-NetPulse-Token", "fixture")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.batchPing.Start("127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	started := s.batchPing.Status().StartedAt
	if started <= 0 {
		t.Fatal(started)
	}
	var flags map[string]bool
	get("", &flags)
	if !flags["batch"] {
		t.Fatal(flags)
	}
	for range 2 {
		var rows []activityDetail
		get("?details=1", &rows)
		if len(rows) != 1 || rows[0].Kind != "batch" || rows[0].Target != "127.0.0.1" || rows[0].StartedAt != started || !strings.Contains(rows[0].Progress, "轮") {
			t.Fatal(rows)
		}
	}
	s.batchPing.Close()
	get("", &flags)
	if flags["batch"] {
		t.Fatal(flags)
	}
	var rows []activityDetail
	get("?details=1", &rows)
	if len(rows) != 0 {
		t.Fatal(rows)
	}
}
