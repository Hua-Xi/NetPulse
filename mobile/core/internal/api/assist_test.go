package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"netpulse.mobile/internal/ghostloss"
	"netpulse.mobile/internal/site"
	"strings"
	"testing"
)

func TestAssistRoutesPreviewRequiresSelectionAndSecretsStayLocal(t *testing.T) {
	store, err := site.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := New("127.0.0.1:7811", "local-token", store)
	call := func(method, path, token, body string) (int, string) {
		req := httptest.NewRequest(method, "http://127.0.0.1:7811/api/assist/"+path, bytes.NewBufferString(body))
		req.Header.Set("Origin", "http://127.0.0.1:7811")
		req.Header.Set("X-NetPulse-Token", token)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	if status, _ := call("GET", "catalog", "", ""); status != 403 {
		t.Fatal("catalog exposed")
	}
	if status, _ := call("GET", "ask", "local-token", ""); status != 405 {
		t.Fatal(status)
	}
	status, raw := call("POST", "preview", "local-token", `{"question":"检查 192.168.1.2 Wi-Fi"}`)
	if status != 200 || strings.Contains(raw, "192.168") || strings.Contains(raw, "拓扑") || strings.Contains(raw, "资产") {
		t.Fatalf("unsolicited context %s", raw)
	}
	status, raw = call("POST", "preview", "local-token", `{"question":"网络怎么了","ghost":true,"inventory":true,"topology":true,"reports":[{"title":"交换机日志","summary":"TLS 失败，用户名: qa-admin，密码: mock-pwd，主机名: secret-rack，MAC 01:20:30:40:50:60","at":"12:01"}]}`)
	for _, key := range []string{"交换机日志", "幽灵丢包", "资产", "拓扑"} {
		if status != 200 || !strings.Contains(raw, key) {
			t.Fatalf("missing %s", key)
		}
	}
	if strings.Contains(raw, "01:20:30") || strings.Contains(raw, "qa-admin") || strings.Contains(raw, "mock-pwd") || strings.Contains(raw, "secret-rack") || !strings.Contains(raw, "TLS 失败") {
		t.Fatal("MAC disclosed")
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": "先查链路"}}}})
	}))
	defer provider.Close()
	body, _ := json.Marshal(map[string]any{"baseUrl": provider.URL, "model": "mock", "reviewed": "问题", "confirmed": true})
	status, raw = call("POST", "ask", "local-token", string(body))
	if status != 200 || !strings.Contains(raw, "先查链路") {
		t.Fatal(status, raw)
	}
	status, raw = call("POST", "xlsx", "local-token", `{"siteId":"default","masked":true}`)
	if status != 200 || !strings.Contains(raw, "UEsD") {
		t.Fatal(status, "bad workbook")
	}
	if strings.Contains(string(store.Export()), "local-token") || strings.Contains(string(store.Export()), "先查链路") {
		t.Fatal("AI data persisted to site")
	}
}

func TestGhostPreviewDistinguishesHopsWithoutSharingAddresses(t *testing.T) {
	r := ghostloss.Report{Config: ghostloss.Config{Targets: []string{"192.0.2.10", "", "", "private.example"}}, Frames: []ghostloss.Frame{
		{Points: []ghostloss.Point{{OK: true, RTT: 2}, {}, {}, {}}},
		{Points: []ghostloss.Point{{OK: true, RTT: 4}, {}, {}, {Unknown: true}}},
	}}
	text := strings.Join(ghostSummary(r), "\n")
	for _, want := range []string{"2 轮", "本机网关：2 次回应", "4.0 毫秒", "公网目标：0 次回应，1 次未回应，1 次未知"} {
		if !strings.Contains(text, want) {
			t.Fatal(text)
		}
	}
	if strings.Contains(text, "private.example") || strings.Contains(text, "192.0.2.10") {
		t.Fatal("shared raw target")
	}
}
