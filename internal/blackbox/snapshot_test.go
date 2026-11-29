package blackbox

import (
	"context"
	"testing"
	"time"
)

func TestFaultSnapshotAtStart(t *testing.T) {
	r, e := Open(t.TempDir(), false)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	calls := 0
	cfg := Config{Days: 7, Interval: 5}
	at := time.Now().Unix() - 20
	collect := func(context.Context) Snapshot { calls++; n := 2; return Snapshot{at, "通", "不通", &n} }
	for i, k := range []string{"断线", "断线", "正常", "丢包"} {
		if e = r.recordWithSnapshot(context.Background(), at+int64(i*5), cfg, []Event{{Target: "192.0.2.1", Kind: k}}, collect); e != nil {
			t.Fatal(e)
		}
	}
	ev, e := r.Events(24)
	if e != nil || calls != 2 || len(ev) < 2 {
		t.Fatal(calls, ev, e)
	}
	for _, v := range ev {
		if v.Snapshot != nil && (*v.Snapshot.Routes != 2 || v.Snapshot.Gateway != "通") {
			t.Fatal(v)
		}
	}
	if ev[0].Snapshot == nil {
		t.Fatal("snapshot missing")
	}
}
