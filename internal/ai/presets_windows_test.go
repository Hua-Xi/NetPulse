package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDPAPIPresetsStayOutOfUIAndDisk(t *testing.T) {
	dir := t.TempDir()
	store, e := storage.Open(filepath.Join(dir, "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s := Presets{Store: store}
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/test:generateContent" || r.Header.Get("x-goog-api-key") != testKey {
			t.Error("bad test request")
		}
		w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"OK"}]},"finishReason":"STOP"}]}`))
	}))
	defer srv.Close()
	p := Preset{Name: "one", Model: "test", BaseURL: srv.URL, Protocol: "gemini", Mask: true}
	if e = s.Save(ctx, p, testKey, false); e != nil {
		t.Fatal(e)
	}
	if e = s.Select(ctx, "one"); e != nil {
		t.Fatal(e)
	}
	if e = s.Test(ctx, ""); e != nil {
		t.Fatal(e)
	}
	p.Name = "two"
	if e = s.Save(ctx, p, "", false); e != nil {
		t.Fatal(e)
	}
	settings, e := s.Settings(ctx)
	b, _ := json.Marshal(settings)
	if e != nil || len(settings.Presets) != 2 || settings.Active != "one" || strings.Contains(string(b), testKey) {
		t.Fatal("metadata leak or invalid list")
	}
	p.Name = "one"
	p.BaseURL = "https://example.invalid"
	if s.Save(ctx, p, "", false) == nil {
		t.Fatal("credential forwarded to changed endpoint")
	}
	if e = s.Delete(ctx, "one"); e != nil {
		t.Fatal(e)
	}
	settings, _ = s.Settings(ctx)
	if settings.Active != "" {
		t.Fatal(settings)
	}
	files, _ := os.ReadDir(dir)
	for _, file := range files {
		body, _ := os.ReadFile(filepath.Join(dir, file.Name()))
		if strings.Contains(string(body), testKey) {
			t.Fatal("plaintext credential on disk")
		}
	}
}
