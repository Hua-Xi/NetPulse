package diag

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"
)

func TestReportsEscapeUntrustedInputAndRemainOffline(t *testing.T) {
	session := map[string]any{"id": "test", "kind": "ping", "target": "<script>alert(1)</script>", "state": "completed", "samples": []any{map[string]any{"seq": 1, "address": "=HYPERLINK(\"https://evil\")", "status": "timeout", "error": "<img src=x onerror=alert(1)>"}}}
	html, err := ExportHTML(session)
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if strings.Contains(s, "<script>") || strings.Contains(s, "<img src=x") {
		t.Fatal("unescaped HTML")
	}
	if strings.Contains(s, "<script src=") || strings.Contains(s, "<link ") {
		t.Fatal("external report resources")
	}
	csvBytes, err := ExportCSV(session)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(csvBytes), "\ufeff"))).ReadAll()
	if err != nil || rows[1][8] != "'=HYPERLINK(\"https://evil\")" {
		t.Fatal("unsafe spreadsheet cell", rows, err)
	}
	jsonBytes, err := ExportJSON(session)
	if err != nil || !json.Valid(jsonBytes) {
		t.Fatal("invalid JSON", err)
	}
}

func TestCSVFormulaGuardsAndMissingData(t *testing.T) {
	for _, value := range []string{"=1+1", " -2+3", "@SUM(A1)", "\tformula", "\rformula", "+cmd"} {
		if !strings.HasPrefix(safeCell(value), "'") {
			t.Fatal("unsafe cell", value)
		}
	}
	if _, err := ExportHTML([]int{1}); err == nil {
		t.Fatal("accepted non-object")
	}
	if _, err := ExportCSV(nil); err == nil {
		t.Fatal("accepted null object")
	}
	if _, err := ExportHTML(map[string]any{"samples": []any{map[string]any{"status": "success", "rttMs": 0}}}); err != nil {
		t.Fatal(err)
	}
}

func TestKnownCodeHasSpecificGuidance(t *testing.T) {
	e := ExplanationFor("error", 11009)
	if !strings.Contains(e.Title, "分片") || e.Advice == "" {
		t.Fatal(e)
	}
	if ExplanationFor("ttl_expired", 0).Advice == "" {
		t.Fatal("missing MTR guidance")
	}
}

func TestExtendedKindsProduceCSVRows(t *testing.T) {
	session := map[string]any{"sizeResults": []any{map[string]any{"size": 1400, "stats": map[string]any{"sent": 3, "received": 2, "lossPercent": 33.3}}}, "sweepResults": []any{map[string]any{"address": "192.0.2.1", "mac": "00:50:56:00:00:01", "vendor": "VMware, Inc.", "online": true}}, "mtuResult": map[string]any{"trials": []any{map[string]any{"mtu": 1500, "status": "success", "rttMs": 1}}}}
	data, err := ExportCSV(session)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff"))).ReadAll()
	if err != nil || len(rows) != 4 {
		t.Fatal("missing extended data rows", rows, err)
	}
	if rows[1][13] != "3" || rows[1][23] != "1400" || rows[2][25] != "00:50:56:00:00:01" || rows[3][24] != "1500" {
		t.Fatal("missing extended values", rows)
	}
}

func TestChartHasBreakAcrossMissingResponses(t *testing.T) {
	s := map[string]any{"samples": []any{map[string]any{"status": "success", "rttMs": 1}, map[string]any{"status": "timeout"}, map[string]any{"status": "success", "rttMs": 2}}}
	data, err := ExportHTML(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `d="M35.00 105.00 M955.00 25.00"`) {
		t.Fatal("chart must not connect across timeouts")
	}
}

func TestMTRChangesAndFallbackEvidenceAreExported(t *testing.T) {
	session := map[string]any{"round": 5, "loopDetected": true, "samples": []any{map[string]any{"protocol": "icmp", "status": "timeout", "fallback": true, "fallbackPort": 443, "fallbackStatus": "success", "fallbackRttMs": 1.23}}, "routeChanges": []any{map[string]any{"round": 4, "ttl": 3, "time": "2026-11-28T12:00:00Z", "from": "192.0.2.1", "to": "=untrusted"}}}
	data, err := ExportCSV(session)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	columns := map[string]int{}
	for i, name := range rows[0] {
		columns[name] = i
	}
	if rows[1][columns["TCP补充状态"]] != "success" || rows[1][columns["TCP补充RTTms"]] != "1.23" || rows[1][columns["MTR轮次"]] != "5" {
		t.Fatal("missing fallback evidence", rows)
	}
	if rows[2][columns["记录类型"]] != "routeChanges" || rows[2][columns["MTR轮次"]] != "4" || rows[2][columns["疑似环路"]] != "true" || rows[2][columns["原路由地址"]] != "192.0.2.1" || rows[2][columns["新路由地址"]] != "'=untrusted" {
		t.Fatal("missing/unsafe route evidence", rows)
	}
	html, err := ExportHTML(session)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "<h2>路由变化记录</h2>") || !strings.Contains(string(html), "疑似环路") {
		t.Fatal("missing visible route-change table")
	}
}
