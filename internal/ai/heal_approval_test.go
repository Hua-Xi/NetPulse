package ai

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRepairToolsRequireIndividualApproval(t *testing.T) {
	for _, name := range []string{"heal_flush_dns", "heal_renew_dhcp", "heal_clear_arp", "heal_disable_stale_proxy", "heal_switch_dns", "heal_set_metric", "heal_apply_nic_guarded"} {
		t.Run(name, func(t *testing.T) {
			for _, allow := range []bool{false, true} {
				engine, rec := newTestEngine(t)
				var calls atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					if calls.Add(1) == 1 {
						toolAnswer(w, name, `{"interface":7,"planId":"ef112233445566778899aaaa"}`)
					} else {
						textAnswer(w, "已完成")
					}
				}))
				defer server.Close()
				launch(t, engine, preset(server, "openai"))
				v := until(t, engine, func(v View) bool { return v.State == "approval" })
				if len(v.Cards) != 1 || v.Cards[0].Risk != Mutating || rec.probes.Load() != 0 {
					t.Fatalf("approval card %+v", v.Cards)
				}
				if err := engine.Decide(v.TurnID, v.Cards[0].ID, allow); err != nil {
					t.Fatal(err)
				}
				final(t, engine)
				if (rec.probes.Load() == 1) != allow {
					t.Fatal("unexpected execution count", rec.probes.Load())
				}
			}
		})
	}
}
