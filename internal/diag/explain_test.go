package diag

import (
	"encoding/csv"
	"strings"
	"testing"
)

func TestHTTPCommonStatusesHaveSpecificChineseGuidance(t *testing.T) {
	cases := map[int]string{301: "永久重定向", 302: "临时重定向", 304: "缓存内容未变化", 400: "请求格式有误", 401: "身份认证", 403: "访问被拒绝", 404: "资源未找到", 408: "服务器等待请求超时", 429: "请求过于频繁", 500: "服务器内部异常", 502: "异常上游响应", 503: "服务暂时不可用", 504: "网关等待上游超时"}
	for code, want := range cases {
		e := ExplanationForResult("success", 0, code)
		if !strings.Contains(e.Title, want) || !strings.Contains(e.Cause, "传输可达") || e.Advice == "" {
			t.Errorf("HTTP %d: %+v", code, e)
		}
	}
	for code := 200; code <= 599; code++ {
		e := ExplanationForResult("success", 0, code)
		if !strings.Contains(e.Title, "HTTP") || e.Cause == "" || e.Advice == "" {
			t.Fatalf("HTTP %d lacks category fallback", code)
		}
	}
}

func TestHTTPDoesNotHideConcurrentTransportFailure(t *testing.T) {
	e := ExplanationForResult("timeout", 10060, 200)
	if !strings.Contains(e.Cause, "本次探测仍报告") || !strings.Contains(e.Cause, "没有完成连接或收到所需数据") {
		t.Fatal(e)
	}
	if ExplanationForResult("timeout", 0, 0) != ExplanationFor("timeout", 0) {
		t.Fatal("non-HTTP result changed")
	}
}

func TestWinsockAndGeneralICMPFailuresHaveChineseGuidance(t *testing.T) {
	for _, code := range []uint32{10061, 10060, 10051, 10065, 10049, 11050} {
		e := ExplanationFor("error", code)
		if e.Title == "探测未完成" || e.Cause == "" || e.Advice == "" {
			t.Errorf("code %d: %+v", code, e)
		}
	}
}

func TestHTTP503ExportPreservesTransportSuccess(t *testing.T) {
	s := map[string]any{"samples": []any{map[string]any{"protocol": "http", "status": "success", "httpStatus": 503}}, "stats": map[string]any{"sent": 1, "received": 1, "lossPercent": 0}}
	data, err := ExportCSV(s)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[1][10] != "success" || !strings.Contains(rows[1][21], "传输可达") || !strings.Contains(rows[1][21], "维护") || rows[2][14] != "1" {
		t.Fatal("HTTP response reclassified", rows)
	}
	html, err := ExportHTML(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "服务器暂时不能处理请求") {
		t.Fatal("missing specific HTTP explanation")
	}
}
