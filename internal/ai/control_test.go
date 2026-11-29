package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestStopWaitsForRunningProbe(t *testing.T) {
	r := NewRegistry(nil, nil)
	entered, exited := make(chan struct{}), make(chan struct{})
	err := r.Register(Tool{Name: "observe", Description: "fixture", Risk: ReadOnly, Schema: Object{"type": "object", "additionalProperties": false, "properties": Object{}, "required": []string{}}}, func(ctx context.Context, _ Object) (Result, error) {
		close(entered)
		<-ctx.Done()
		close(exited)
		return Result{}, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { toolAnswer(w, "observe", "{}") }))
	defer srv.Close()
	e := NewEngine(context.Background(), r)
	defer e.Close()
	launch(t, e, preset(srv, "openai"))
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("probe never started")
	}
	e.Close()
	select {
	case <-exited:
	default:
		t.Fatal("worker survived engine close")
	}
	if v := e.View(); v.State != "stopped" {
		t.Fatal(v)
	}
}
func TestTeachingPauseApprovalAndAutomaticCooldown(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			toolAnswer(w, "get_env_and_nics", "{}")
			return
		}
		textAnswer(w, "完成")
	}))
	defer srv.Close()
	e, spy := newTestEngine(t)
	p := preset(srv, "openai")
	turn := Turn{Prompt: "请解释", Mode: "teach", AllRead: true, Automatic: true}
	if err := e.Start(p, "", turn, nil); err != nil {
		t.Fatal(err)
	}
	v := until(t, e, func(v View) bool { return v.State == "approval" })
	if err := e.Control(v.TurnID, "pause", ""); err != nil {
		t.Fatal(err)
	}
	if e.Decide(v.TurnID, 1, true) == nil || spy.reads.Load() != 0 {
		t.Fatal("paused approval executed")
	}
	if err := e.Control(v.TurnID, "resume", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.Decide(v.TurnID, 1, true); err != nil {
		t.Fatal(err)
	}
	if final(t, e).State != "done" || spy.reads.Load() != 1 {
		t.Fatal(e.View())
	}
	if e.Start(p, "", turn, nil) == nil {
		t.Fatal("automatic cooldown bypassed")
	}
	turn.Automatic = false
	if err := e.Start(p, "", turn, nil); err != nil {
		t.Fatal(err)
	}
	if v := final(t, e); len(v.Previous) != 1 || v.State != "done" {
		t.Fatal(v)
	}
}
func TestPresetBoundsAndNoCredentialRedirect(t *testing.T) {
	var hits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer first.Close()
	p := preset(first, "openai")
	_, err := converse(context.Background(), p, testKey, "diagnose", []message{{Role: "user", Text: "ping"}}, nil, false, nil)
	if err == nil || hits.Load() != 0 || strings.Contains(err.Error(), testKey) {
		t.Fatal("redirect forwarded")
	}
	for _, n := range []int{-1, 16, 1000} {
		p.MaxSteps = n
		if p.validate() == nil {
			t.Fatal(n)
		}
	}
	p.MaxSteps = 0
	if err := p.validate(); err != nil || p.MaxSteps != 8 || p.Cooldown != 300 {
		t.Fatal(p, err)
	}
}
func TestProviderReplayPreservesSignatureAndMasksNewIP(t *testing.T) {
	a := answer{Text: "发现 192.168.0.55", Calls: []Call{{Args: `{"target":"192.168.0.55"}`}}, Parts: []json.RawMessage{json.RawMessage(`{"functionCall":{"name":"run_ping","args":{"target":"192.168.0.55"}},"thoughtSignature":"opaque-signature"}`)}}
	m := NewMasker(nil)
	a.remask(m)
	b, _ := json.Marshal(a)
	if strings.Contains(string(b), "192.168.") || !strings.Contains(string(b), "opaque-signature") || !strings.Contains(m.Restore(a.Text), "192.168.0.55") {
		t.Fatal(string(b))
	}
}
