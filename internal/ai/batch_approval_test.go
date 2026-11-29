package ai

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBatchRangeNeedsApprovalAndCannotExpand(t *testing.T) {
	e, spy := newTestEngine(t)
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			toolAnswer(w, "run_port_scan", `{"target":"127.0.0.1,127.0.0.2","ports":"22,80,443"}`)
		} else {
			textAnswer(w, "结束")
		}
	}))
	defer s.Close()
	launch(t, e, preset(s, "openai"))
	v := until(t, e, func(v View) bool { return v.State == "approval" })
	if len(v.Cards) != 1 || v.Cards[0].Risk != HighLoad || spy.probes.Load() != 0 {
		t.Fatal(v)
	}
	if err := e.Decide(v.TurnID, 1, true); err != nil {
		t.Fatal(err)
	}
	final(t, e)
	if spy.probes.Load() != 1 {
		t.Fatal("approved tool did not run")
	}
	reg := NewRegistry(nil, nil)
	for _, args := range []string{`{"target":"127.0.0.1-17","ports":"80"}`, `{"target":"127.0.0.1","ports":"1-65535"}`, `{"target":"127.0.0.1","port":80,"ports":"80"}`} {
		if _, _, err := reg.check("run_port_scan", args); err == nil {
			t.Fatal(args)
		}
	}
}
