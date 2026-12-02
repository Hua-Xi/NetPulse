package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestQuestionOnlyMockTLS(t *testing.T) {
	const secret = "mock-ticket-42"
	mock := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+secret {
			t.Error("incorrect request")
		}
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		encoded, _ := json.Marshal(body)
		if _, ok := body["tools"]; ok || strings.Contains(string(encoded), secret) || strings.Contains(string(encoded), "10.60.3.1") || len(body["messages"].([]any)) != 2 {
			t.Error("question leaked data or contained tools")
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": "测网关；" + secret}}}})
	}))
	defer mock.Close()
	out, e := Answer(context.Background(), Ask{mock.URL + "/v1", "local-test", secret, "在 10.60.3.1 查什么？ " + secret, true}, mock.Client())
	if e != nil || strings.Contains(out, secret) || !strings.Contains(out, "测网关") {
		t.Fatalf("%q %v", out, e)
	}
}

func TestNetworkGuardsAndGenericErrors(t *testing.T) {
	t.Run("unencrypted and credentialed addresses", func(t *testing.T) {
		for _, base := range []string{"http://192.168.4.2/v1", "http://example.org/v1", "https://user:pass@example.org/v1", "https://example.org/v1?token=t", "https://example.org/a/../b"} {
			if _, e := Endpoint(base, "model"); e == nil {
				t.Fatal(base)
			}
		}
		for _, v := range []Ask{{"http://127.0.0.1:1", "foo", "key", "question", true}, {"https://example.test", "foo", "", "question", false}} {
			if _, e := Answer(context.Background(), v, nil); e == nil {
				t.Fatal("sensitive or unapproved request allowed")
			}
		}
	})
	t.Run("redirect and raw provider error", func(t *testing.T) {
		touched := false
		next := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { touched = true }))
		defer next.Close()
		mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", next.URL)
			w.WriteHeader(307)
			w.Write([]byte("secret provider debug payload"))
		}))
		defer mock.Close()
		_, e := Answer(context.Background(), Ask{mock.URL, "test", "", "问题", true}, nil)
		if e == nil || touched || strings.Contains(e.Error(), "secret") || !strings.Contains(e.Error(), "307") {
			t.Fatal(e)
		}
	})
}
