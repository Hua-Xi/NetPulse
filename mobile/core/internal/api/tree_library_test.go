// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"netpulse.mobile/internal/playbook"
	"netpulse.mobile/internal/site"
)

func TestPlaybookLibrarySurvivesCoreAndOriginRestart(t *testing.T) {
	dir := t.TempDir()
	httpCall := func(host, token, method, path, body string) []byte {
		t.Helper()
		store, e := site.Open(dir)
		if e != nil {
			t.Fatal(e)
		}
		server := New(host, token, store)
		defer server.Close()
		req := httptest.NewRequest(method, "http://"+host+"/api/"+path, strings.NewReader(body))
		req.Header.Set("Origin", "http://"+host)
		req.Header.Set("X-NetPulse-Token", token)
		w := httptest.NewRecorder()
		server.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	const saved = `{"trees":[{"schema":"netpulse.playbook/2","name":"换端口仍可编辑","start":"a","nodes":[{"id":"a","type":"probe","title":"测试","action":"health","routes":[{"next":"b"}]},{"id":"b","type":"ending","title":"收尾","steps":["完成"]}]}],"legacy":true}`
	out := httpCall("127.0.0.1:18091", "old", "POST", "trees/library/merge", saved)
	if !bytes.Contains(out, []byte("换端口仍可编辑")) {
		t.Fatal(string(out))
	}
	fresh := httpCall("127.0.0.1:19298", "new", "GET", "trees/library", "")
	var trees []playbook.Tree
	if e := json.Unmarshal(fresh, &trees); e != nil || len(trees) != 1 || trees[0].Name != "换端口仍可编辑" {
		t.Fatal(string(fresh), e)
	}
	out = httpCall("127.0.0.1:19298", "new", "POST", "trees/library/merge", saved)
	if !bytes.Contains(out, []byte(`"duplicates":1`)) {
		t.Fatal(string(out))
	}
}
