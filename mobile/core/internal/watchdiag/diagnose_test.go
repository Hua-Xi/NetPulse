// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"encoding/json"
	"net/netip"
	"strings"
	"testing"

	"netpulse.mobile/internal/lanbench"
	"netpulse.mobile/internal/nvrmetrics"
)

func TestSegmentAnalysisAndVerdicts(t *testing.T) {
	targets := []Target{{"10.1.1.2", Access}, {"10.1.2.2", Platform}, {"10.1.3.2", Core}}
	frames := make([]Frame, 30)
	for i := range frames {
		frames[i] = Frame{{OK: true, RTT: 2}, {OK: true, RTT: 6}, {OK: i > 1, RTT: 16}}
	}
	result := Analyze(targets, frames)
	if !result.Bad || result.Groups[2].Loss < 6 || result.Groups[2].P95 != 16 || !strings.Contains(result.Verdict, "对侧核心") {
		t.Fatalf("%+v", result)
	}
	if Analyze(targets, frames[:29]).Bad {
		t.Fatal("不足 30 轮不应自动判责")
	}
	r := Result{Segment: result, Recorders: []Recorder{{IP: "10.1.1.2", Online: 10}}}
	makeVerdict(&r)
	if r.Verdict != "跨层链路拥堵或丢包" || r.Checked != 1 {
		t.Fatalf("%+v", r)
	}
	frames[0][2].OK = true
	frames[1][2].OK = true
	result = Analyze(targets, frames)
	normal := Result{Segment: result, Recorders: []Recorder{{Online: 10}}}
	makeVerdict(&normal)
	if normal.Verdict != "整体正常" {
		t.Fatalf("%+v", normal)
	}
	high := Result{Segment: result, Recorders: []Recorder{{Online: 10, Streams: nvrmetrics.Summary{ConfigMbps: 454, High: []nvrmetrics.Stream{{ID: "1"}}}}}}
	makeVerdict(&high)
	if high.Verdict != "码流偏高建议瘦身" || high.HighStreams != 1 || len(high.Actions) < 1 {
		t.Fatalf("%+v", high)
	}
}

func TestDiscoveryScopeAndAIEvidence(t *testing.T) {
	scope := netip.MustParsePrefix("10.1.1.1/24")
	rows, targets, _ := discoverTargets(scope, []Device{
		{IP: "10.1.1.2", Kind: "录像机", Vendor: "海康威视"},
		{IP: "10.1.1.3", Kind: "录像机", Vendor: "大华"},
		{IP: "10.1.1.3", Kind: "录像机", Vendor: "大华"},
		{IP: "10.1.2.4", Kind: "录像机", Vendor: "大华"},
		{IP: "8.8.8.8", Kind: "录像机", Vendor: "海康"},
	}, Device{IP: "10.6.1.8", Vendor: "dahua"}, "10.1.1.5", "10.1.1.254")
	if len(rows) != 2 || len(targets) != 4 || rows[0].IP != "10.1.1.2" || rows[1].IP != "10.6.1.8" {
		t.Fatalf("%+v %+v", rows, targets)
	}
	r := &Result{Recorders: []Recorder{{IP: rows[0].IP, Error: "credentials in unsafe fields should not be sent"}}, Checked: 1}
	b, _ := json.Marshal(Evidence(lanbench.ClientStatus{Target: "192.168.0.45", Result: &lanbench.Result{Protection: "192.168.0.45"}}, Status{Mode: "network", Report: r}))
	if strings.Contains(string(b), "192.168") || strings.Contains(string(b), rows[0].IP) || strings.Contains(string(b), "credentials") {
		t.Fatal("AI 证据泄漏原始字段")
	}
}
