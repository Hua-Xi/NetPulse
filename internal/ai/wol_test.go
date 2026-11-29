package ai

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestWakeRequiresExplicitApproval(t *testing.T) {
	for _, allow := range []bool{false, true} {
		e, r := newTestEngine(t)
		var n atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if n.Add(1) == 1 {
				toolAnswer(w, "send_wol", `{"mac":"00:11:22:33:44:55"}`)
			} else {
				textAnswer(w, "ok")
			}
		}))
		launch(t, e, preset(srv, "openai"))
		v := until(t, e, func(v View) bool { return v.State == "approval" })
		if r.probes.Load() != 0 {
			t.Fatal("executed before approval")
		}
		if err := e.Decide(v.TurnID, v.Cards[0].ID, allow); err != nil {
			t.Fatal(err)
		}
		final(t, e)
		srv.Close()
		want := int32(0)
		if allow {
			want = 1
		}
		if r.probes.Load() != want {
			t.Fatal(allow, r.probes.Load())
		}
	}
	reg := NewRegistry(nil, nil)
	if _, _, e := reg.check("send_wol", `{"mac":"ff:ff:ff:ff:ff:ff"}`); e == nil {
		t.Fatal("broadcast recipient accepted")
	}
}
