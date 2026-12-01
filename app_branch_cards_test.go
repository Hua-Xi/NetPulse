package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/playbook"
	"strings"
	"testing"
)

func TestTrialCardUsesExpectedStatusAndBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201); w.Write([]byte("ready")) }))
	defer server.Close()
	a := App{ctx: context.Background()}
	n := playbook.Node{ID: "x", Type: "probe", Action: "http_check", Params: &playbook.Params{URL: server.URL, ExpectStatus: 201, Match: "rea.y"}, Routes: []playbook.Route{{Next: "end"}}}
	r, e := a.executeCard(n, "", 0, false)
	if e != nil || r.Status != "green" || r.Next != "end" {
		t.Fatal(r, e)
	}
	n.Params.Match = "wrong"
	r, e = a.executeCard(n, "", 0, false)
	if e != nil || r.Status != "red" {
		t.Fatal(r, e)
	}
	if _, e = a.TryBranchCard(`{"type":"probe","action":"scan","params":{"target":"10.2.0.0/24"}}`, "", 0, false); e == nil || !strings.Contains(e.Error(), "确认") {
		t.Fatal(e)
	}
}
