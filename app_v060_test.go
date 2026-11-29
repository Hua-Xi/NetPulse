package main

import (
	"context"
	"netpulse/internal/autoheal"
	"netpulse/internal/storage"
	"netpulse/internal/switchcli"
	"path/filepath"
	"testing"
)

func TestRepairCardIsBoundToObservedInterfaceAndAction(t *testing.T) {
	r := autoheal.Report{Evidence: autoheal.Evidence{Index: 8}, Plans: []autoheal.Plan{{ID: "observed", Tool: "heal_set_metric"}}}
	for _, v := range []struct {
		index    int
		id, tool string
		allow    bool
	}{{8, "observed", "heal_set_metric", true}, {8, "other", "heal_set_metric", false}, {7, "observed", "", false}, {8, "observed", "heal_renew_dhcp", false}, {0, "observed", "", false}} {
		_, err := matchHeal(r, v.index, v.id, v.tool)
		if (err == nil) != v.allow {
			t.Fatal(v, err)
		}
	}
	a := App{}
	if _, err := a.HealApply(8, "observed", false); err == nil {
		t.Fatal("unconfirmed action accepted")
	}
}
func TestCableEvidenceBoundedByProject(t *testing.T) {
	newSite := func() *App {
		db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { db.Close() })
		return &App{store: db, ctx: context.Background()}
	}
	a, b := newSite(), newSite()
	for i := 0; i < 23; i++ {
		if err := a.rememberCable(a.ctx, CableEvidence{Device: "switch", Source: "TDR", Pairs: []switchcli.Pair{{Pair: "A", State: "Open"}}}); err != nil {
			t.Fatal(err)
		}
	}
	rows, err := a.FiberEvidence()
	if err != nil || len(rows) != 20 || len(rows[0].Pairs) != 1 {
		t.Fatal(len(rows), err)
	}
	separate, err := b.FiberEvidence()
	if err != nil || len(separate) != 0 {
		t.Fatal(separate, err)
	}
}
