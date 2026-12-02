package api

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/blackbox"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/perf"
	"netpulse.mobile/internal/site"
)

type measureFixture struct {
	*Server
	t *testing.T
}

func openMeasureFixture(t *testing.T, dir string) measureFixture {
	t.Helper()
	store, err := site.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	server := New("127.0.0.1:12345", "test-key", store)
	t.Cleanup(server.Close)
	return measureFixture{server, t}
}

func (f measureFixture) call(method, path string, body, out any, want int) []byte {
	f.t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequest(method, "http://"+f.host+"/api/"+path, bytes.NewReader(b))
	req.Header.Set("X-NetPulse-Token", f.token)
	req.Header.Set("Origin", "http://"+f.host)
	w := httptest.NewRecorder()
	f.ServeHTTP(w, req)
	if w.Code != want {
		f.t.Fatalf("%s: want %d got %d: %s", path, want, w.Code, w.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			f.t.Fatal(path, err)
		}
	}
	return w.Body.Bytes()
}

func (f measureFixture) await(kind string, predicate func(measureTask) bool) measureTask {
	f.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		var tasks struct{ Speed, Lan, Ghost measureTask }
		f.call("GET", "measure/status", nil, &tasks, 200)
		task := map[string]measureTask{"speed": tasks.Speed, "lan": tasks.Lan, "ghost": tasks.Ghost}[kind]
		if predicate(task) {
			return task
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("%s did not reach expected state", kind)
	return measureTask{}
}

func TestRecorderRecoveryAndPrivateHTML(t *testing.T) {
	dir := t.TempDir()
	f := openMeasureFixture(t, dir)
	targets := []string{"127.0.0.1", "127.0.0.2", "127.0.0.3", "127.0.0.4"}
	conf := ghostloss.Config{Targets: targets, IntervalMS: 500, DurationSec: 15, ThresholdMS: 100}
	f.call("POST", "measure/ghost-start", conf, nil, 200)
	f.call("POST", "measure/ghost-start", conf, nil, 400)
	f.await("ghost", func(task measureTask) bool { return task.Count >= 2 })
	f.call("POST", "measure/ghost-stop", struct{}{}, nil, 200)
	done := f.await("ghost", func(task measureTask) bool { return !task.Running })
	if !done.Cancelled || len(done.Latest.Points) != 4 || done.Config == nil || done.Config.Targets[2] != targets[2] {
		t.Fatal(done)
	}
	var autosaved []blackbox.Entry
	f.call("GET", "measure/records", nil, &autosaved, 200)
	if len(autosaved) != 1 {
		t.Fatalf("manual stop did not autoarchive: %v", autosaved)
	}
	var saved, again struct{ ID string }
	f.call("POST", "measure/save", struct{}{}, &saved, 200)
	f.call("POST", "measure/save", struct{}{}, &again, 200)
	if saved.ID != autosaved[0].ID || saved != again {
		t.Fatal(saved, again)
	}

	if _, err := f.measure.readCurrentSite(); err != nil {
		t.Fatal(err)
	}
	p, _ := f.store.Snapshot()
	if err := f.store.Import(p); err != nil {
		t.Fatal(err)
	}
	if _, err := f.measure.readCurrentSite(); err == nil {
		t.Fatal("previous site recording was attached to new site")
	}
	if raw := f.call("GET", "export", nil, nil, 200); bytes.Contains(raw, []byte(saved.ID)) {
		t.Fatal("private capture in handover")
	}
	f.Close()
	f = openMeasureFixture(t, dir)
	var list []blackbox.Entry
	f.call("GET", "measure/records", nil, &list, 200)
	if len(list) != 1 || list[0].ID != saved.ID {
		t.Fatal(list)
	}
	f.call("POST", "measure/replay", map[string]string{"id": "../site"}, nil, 400)
	var replay ghostloss.Report
	f.call("POST", "measure/replay", saved, &replay, 200)
	if len(replay.Frames) < 2 || replay.Config.Targets[2] != targets[2] {
		t.Fatal(replay)
	}
	var html map[string][]byte
	f.call("POST", "measure/html", map[string]any{"id": saved.ID, "masked": true}, &html, 200)
	capsule := string(html["base64"])
	if !strings.Contains(capsule, "<svg") || !strings.Contains(capsule, "script-src 'sha256-") {
		t.Fatal("missing offline player")
	}
	for _, ip := range targets {
		if strings.Contains(capsule, ip) {
			t.Fatal("address in masked HTML")
		}
	}
	f.call("POST", "measure/remove", saved, nil, 200)
	f.call("POST", "measure/replay", saved, nil, 400)
	f.call("GET", "measure/records", nil, &list, 200)
	if len(list) != 0 {
		t.Fatal(list)
	}
}

func TestLANServerTaskClosesAndTicketStaysPrivate(t *testing.T) {
	f := openMeasureFixture(t, t.TempDir())
	cfg := map[string]any{"ip": "127.0.0.1", "port": 0, "rateMbps": 1}
	var ticket perf.Ticket
	f.call("POST", "measure/lan-start", cfg, &ticket, 200)
	if ticket.Token == "" || ticket.Listen == "" {
		t.Fatal("missing pairing data")
	}
	f.call("GET", "measure/lan-ticket", nil, nil, 405)
	f.call("POST", "measure/lan-start", cfg, nil, 400)
	for _, path := range []string{"measure/status", "activities", "export"} {
		if raw := f.call("GET", path, nil, nil, 200); bytes.Contains(raw, []byte(ticket.Token)) {
			t.Fatal(path, "exposed secret")
		}
	}
	var result struct {
		Lan bool `json:"lan"`
	}
	f.call("GET", "activities", nil, &result, 200)
	if !result.Lan {
		t.Fatal("global running indicator missing")
	}
	f.call("POST", "measure/lan-client", map[string]any{"config": perf.Config{Target: ticket.Listen, Direction: "both", Seconds: 1, RateMbps: 1}, "token": ticket.Token}, nil, 200)
	speed := f.await("speed", func(task measureTask) bool { return !task.Running })
	if speed.Error != "" || speed.Result == nil {
		t.Fatal(speed.Error)
	}
	lan := f.await("lan", func(task measureTask) bool { return !task.Running })
	if lan.Error != "" || lan.Result == nil {
		t.Fatal(lan.Error)
	}
	data, _ := json.Marshal(speed.Result)
	var report perf.Report
	if json.Unmarshal(data, &report) != nil || report.Down == nil || report.Up == nil || report.Down.Bytes <= 0 || report.Up.Bytes <= 0 {
		t.Fatal("missing received bytes", report)
	}
	f.call("POST", "measure/lan-ticket", struct{}{}, nil, 400)
	f.call("POST", "measure/lan-start", cfg, &ticket, 200)
	f.Close()
	c, err := net.DialTimeout("tcp", ticket.Listen, 300*time.Millisecond)
	if err == nil {
		c.Close()
		t.Fatal("listener survived service shutdown")
	}
}

func TestRecorderAutoarchivesNaturalCompletionAndGracefulShutdown(t *testing.T) {
	dir := t.TempDir()
	f := openMeasureFixture(t, dir)
	conf := ghostloss.Config{Targets: []string{"127.0.0.1"}, DurationSec: 1, IntervalMS: 500}
	f.call("POST", "measure/ghost-start", conf, nil, 200)
	f.await("ghost", func(task measureTask) bool { return !task.Running })
	var entries []blackbox.Entry
	f.call("GET", "measure/records", nil, &entries, 200)
	if len(entries) != 1 {
		t.Fatalf("natural completion did not persist: %v", entries)
	}
	conf.DurationSec = 30
	f.call("POST", "measure/ghost-start", conf, nil, 200)
	f.await("ghost", func(task measureTask) bool { return task.Count >= 1 })
	f.Close()
	f = openMeasureFixture(t, dir)
	f.call("GET", "measure/records", nil, &entries, 200)
	if len(entries) != 2 {
		t.Fatalf("graceful shutdown should add exactly one capture: %v", entries)
	}
	for _, entry := range entries {
		var report ghostloss.Report
		f.call("POST", "measure/replay", map[string]string{"id": entry.ID}, &report, 200)
		if len(report.Frames) == 0 {
			t.Fatal("empty archive")
		}
	}
}

func TestRecorderAutoarchiveFailureAllowsRetry(t *testing.T) {
	dir := t.TempDir()
	f := openMeasureFixture(t, dir)
	scope, _ := f.store.CaptureIdentity()
	recordPath := filepath.Join(dir, "capture-sites", scope, "measure-records")
	if err := os.MkdirAll(filepath.Dir(recordPath), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(recordPath, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	f.call("POST", "measure/ghost-start", ghostloss.Config{Targets: []string{"127.0.0.1"}, DurationSec: 15, IntervalMS: 500}, nil, 200)
	f.await("ghost", func(task measureTask) bool { return task.Count >= 1 })
	f.call("POST", "measure/ghost-stop", struct{}{}, nil, 200)
	f.await("ghost", func(task measureTask) bool { return !task.Running })
	var status struct {
		SavedID   string
		SaveError string
	}
	f.call("GET", "measure/status", nil, &status, 200)
	if status.SavedID != "" || status.SaveError == "" {
		t.Fatal(status)
	}
	if err := os.Remove(recordPath); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		f.call("POST", "measure/save", struct{}{}, nil, 200)
	}
	var entries []blackbox.Entry
	f.call("GET", "measure/records", nil, &entries, 200)
	f.call("GET", "measure/status", nil, &status, 200)
	if len(entries) != 1 || status.SaveError != "" || status.SavedID != entries[0].ID {
		t.Fatal(status, entries)
	}
}

func TestRecorderSiteSwitchDuringSampling(t *testing.T) {
	f := openMeasureFixture(t, t.TempDir())
	original, _ := f.store.Snapshot()
	conf := ghostloss.Config{Targets: []string{"127.0.0.4"}, DurationSec: 30, IntervalMS: 500}
	f.call("POST", "measure/ghost-start", conf, nil, 200)
	f.await("ghost", func(task measureTask) bool { return task.Count >= 1 })
	other := original
	other.Project.ID = "second-project"
	if err := f.store.Import(other); err != nil {
		t.Fatal(err)
	}
	f.await("ghost", func(task measureTask) bool { return !task.Running })
	var entries []blackbox.Entry
	f.call("GET", "measure/records", nil, &entries, 200)
	if len(entries) != 0 {
		t.Fatal("new site lists prior site")
	}
	status := f.call("GET", "measure/status", nil, nil, 200)
	if bytes.Contains(status, []byte("127.0.0.4")) {
		t.Fatal("old live target exposed")
	}
	f.call("POST", "measure/save", struct{}{}, nil, 400)
	if err := f.store.Import(original); err != nil {
		t.Fatal(err)
	}
	f.call("GET", "measure/records", nil, &entries, 200)
	if len(entries) != 1 {
		t.Fatal("record not archived to original site")
	}
	oldID := entries[0].ID
	if err := f.store.Import(other); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"replay", "html", "remove"} {
		f.call("POST", "measure/"+path, map[string]string{"id": oldID}, nil, 400)
	}
}
