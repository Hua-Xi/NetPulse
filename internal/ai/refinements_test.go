package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/storage"
	"path/filepath"
	"strings"
	"testing"
)

func TestProviderMessageIsUsefulAndPrivate(t *testing.T) {
	secret := "long-credential-12345"
	for _, tc := range []struct {
		status     int
		body, want string
	}{{401, `{"error":{"message":"凭据失效 Bearer long-credential-12345"}}`, "凭据失效"}, {429, `{"error":{"message":"quota exceeded on 10.9.8.7"}}`, "quota exceeded"}, {500, `{"error":{"message":"backend down\napi_key=unrelated-secret"}}`, "backend down"}, {404, "upstream HTML: long-credential-12345", "HTTP 404"}} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
		for _, proto := range []string{"openai", "gemini"} {
			p := preset(s, proto)
			_, err := converse(context.Background(), p, secret, "ping", []message{{Role: "user", Text: "test"}}, nil, false, nil)
			if err == nil {
				t.Fatal("expected HTTP error")
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.want) || strings.Contains(msg, secret) || strings.Contains(msg, "unrelated-secret") || strings.Contains(msg, "10.9.8.7") || strings.Contains(msg, "upstream HTML") {
				t.Fatal(msg)
			}
		}
		s.Close()
	}
}
func TestPersistedVoiceAndActualPrompt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	st, e := storage.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var v struct{ Messages []struct{ Content string } }
		if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
			t.Error(err)
		}
		got <- v.Messages[0].Content
		textAnswer(w, "结果正常")
	}))
	defer srv.Close()
	p := preset(srv, "openai")
	p.Voice = "report"
	p.SystemPrompt = "报告中列出现场值 192.168.1.9"
	ps := Presets{Store: st}
	if e = ps.Save(context.Background(), p, "", false); e != nil {
		t.Fatal(e)
	}
	if e = ps.Select(context.Background(), p.Name); e != nil {
		t.Fatal(e)
	}
	st.Close()
	st, e = storage.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	ps.Store = st
	defer st.Close()
	saved, _, e := ps.load(context.Background(), "")
	if e != nil || saved.SystemPrompt != p.SystemPrompt || saved.Voice != "report" {
		t.Fatal(saved, e)
	}
	engine, _ := newTestEngine(t)
	if e = ps.Start(context.Background(), engine, Turn{Prompt: "测试", Mode: "teach"}, nil); e != nil {
		t.Fatal(e)
	}
	if final(t, engine).State != "done" {
		t.Fatal(engine.View())
	}
	prompt := <-got
	if !strings.Contains(prompt, "极简专业报告") || !strings.Contains(prompt, "报告中列出现场值 HOST_") || strings.Contains(prompt, "192.168.1.9") {
		t.Fatal(prompt)
	}
	p.Voice = ""
	if e = p.validate(); e != nil || p.Voice != "buddy" || !strings.Contains(voicePrompt(p.Voice), "靠谱熟人兼老网工") {
		t.Fatal("legacy default")
	}
	p.Voice = "bogus"
	if p.validate() == nil {
		t.Fatal("unsupported style")
	}
}
func TestPinnedServiceRequiresPerCallApproval(t *testing.T) {
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			toolAnswer(w, "run_port_scan", `{"target":"127.0.0.1","port":80}`)
		} else {
			textAnswer(w, "已取消")
		}
	}))
	defer s.Close()
	e, spy := newTestEngine(t)
	launch(t, e, preset(s, "openai"))
	v := until(t, e, func(v View) bool { return v.State == "approval" })
	if v.Cards[0].Risk != HighLoad || spy.probes.Load() != 0 {
		t.Fatal(v)
	}
	if err := e.Decide(v.TurnID, 1, false); err != nil {
		t.Fatal(err)
	}
	if final(t, e).State != "done" || spy.probes.Load() != 0 {
		t.Fatal("refusal ignored")
	}
}
