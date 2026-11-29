package main

import (
	"context"
	"encoding/json"
	"netpulse/internal/mtr"
	"netpulse/internal/session"
	"netpulse/internal/storage"
	"strings"
	"testing"
	"time"
)

func TestOfflinePacketUsesDisplayedRoundAndExcludesSettings(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	a := NewApp()
	a.startup(context.Background())
	defer a.shutdown(context.Background())
	testSecret := "synthetic-settings-marker"
	if err := a.store.PutDocument(a.ctx, "ai-settings", "test", testSecret); err != nil {
		t.Fatal(err)
	}
	s := session.Session{ID: "offline-mtr", Kind: "mtr", Target: "127.0.0.1", State: "completed", StartedAt: time.Now().Format(time.RFC3339Nano), Round: 2, Hops: []mtr.Hop{{TTL: 1, AvgMs: 2.36}}, Playback: []session.MTRFrame{{Round: 1, Hops: []mtr.Hop{{TTL: 1, AvgMs: 1.78}}}}}
	b, _ := json.Marshal(s)
	err := a.store.SaveSession(storage.Record{ID: s.ID, Kind: s.Kind, Target: s.Target, State: s.State, StartedAt: s.StartedAt, Payload: string(b)})
	if err != nil {
		t.Fatal(err)
	}
	packet, err := a.AIPacket("mtr", s.ID, 1)
	if err != nil || !strings.Contains(packet, "1.78") || strings.Contains(packet, "2.36") || strings.Contains(packet, testSecret) {
		t.Fatal(packet, err)
	}
	if _, err = a.AIPacket("ping", s.ID, 0); err == nil {
		t.Fatal("wrong-page context accepted")
	}
	if _, err = a.AIPacket("ai-settings", "", 0); err == nil {
		t.Fatal("settings exposed")
	}
}
