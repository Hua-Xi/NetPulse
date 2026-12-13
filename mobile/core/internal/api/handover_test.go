// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"netpulse.mobile/internal/rectify"
	"netpulse.mobile/internal/site"
	"testing"
)

func TestFieldHandoverRoutes(t *testing.T) {
	st, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	const host = "127.0.0.1:3456"
	s := New(host, "fixture", st)
	defer s.Close()
	call := func(path string, payload any, auth bool, code int, into any) {
		t.Helper()
		method := "GET"
		var body []byte
		if payload != nil {
			method = "POST"
			body, _ = json.Marshal(payload)
		}
		r := httptest.NewRequest(method, "http://"+host+"/api/"+path, bytes.NewReader(body))
		r.Header.Set("Origin", "http://"+host)
		if auth {
			r.Header.Set("X-NetPulse-Token", "fixture")
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
		if into != nil && json.Unmarshal(w.Body.Bytes(), into) != nil {
			t.Fatal("invalid response")
		}
	}
	var prev site.Previous
	var board rectify.Board
	for _, p := range []string{"rectifications", "project/previous"} {
		call(p, nil, false, 403, nil)
	}
	call("rectifications", nil, true, 200, &board)
	req := rectify.Edit{Revision: board.Revision, Item: rectify.Item{Place: "1 号", Issue: "线缆松动", Stage: "open"}}
	call("rectifications", req, true, 200, &board)
	if len(board.Items) != 1 {
		t.Fatal(board)
	}
	call("rectifications", req, true, 400, nil)
	var result struct{ Base64 []byte }
	var preview rectify.Preview
	export := map[string]string{"revision": board.Revision}
	call("rectifications/export", export, false, 403, nil)
	call("rectifications/export", map[string]string{"revision": req.Revision}, true, 400, nil)
	call("rectifications/export", export, true, 200, &result)
	check := map[string]string{"revision": board.Revision, "data": string(result.Base64)}
	call("rectifications/preview", check, false, 403, nil)
	call("rectifications/preview", check, true, 200, &preview)
	if preview.Repeated != 1 || len(preview.Added) != 0 || len(preview.Conflicts) != 0 {
		t.Fatalf("reimport: %+v", preview)
	}
	check["data"] = "unrelated"
	call("rectifications/preview", check, true, 400, nil)
	check["data"] = string(result.Base64)
	call("project/previous", nil, true, 200, &prev)
	call("project/previous", map[string]string{"action": "new", "name": "新现场", "revision": prev.Revision}, true, 200, nil)
	call("rectifications", nil, true, 200, &board)
	if len(board.Items) != 0 {
		t.Fatal("previous notes in new site")
	}
	call("rectifications/preview", check, true, 400, nil)
	check["revision"] = board.Revision
	call("rectifications/preview", check, true, 200, &preview)
	if len(preview.Added) != 1 || preview.Repeated != 0 || len(preview.Conflicts) != 0 {
		t.Fatalf("fresh site: %+v", preview)
	}
	call("rectifications", rectify.Edit{Revision: board.Revision, Transfer: string(result.Base64)}, true, 200, &board)
	if len(board.Items) != 1 || board.Items[0].Place != "1 号" {
		t.Fatal("failed to merge")
	}
	call("project/previous", nil, true, 200, &prev)
	call("project/previous", map[string]string{"action": "restore", "revision": prev.Revision}, true, 200, nil)
	call("rectifications", nil, true, 200, &board)
	if len(board.Items) != 1 {
		t.Fatal("lost notes")
	}
}
