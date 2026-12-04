// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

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
	survey := summarizeSurvey(scope, []Device{
		{IP: "10.1.1.2", Kind: "录像机", Vendor: "海康威视"},
		{IP: "10.1.1.3", Kind: "录像机", Vendor: "大华"},
		{IP: "10.1.1.3", Kind: "录像机", Vendor: "大华"},
		{IP: "10.1.2.4", Kind: "录像机", Vendor: "大华"},
		{IP: "8.8.8.8", Kind: "录像机", Vendor: "海康"},
	})
	rows := survey.Recorders
	if len(rows) != 1 || rows[0].IP != "10.1.1.2" || !survey.blocked["10.1.1.3"] {
		t.Fatalf("%+v", survey)
	}
	targets := pingTargets(scope, []selectedRecorder{{device: rows[0]}, {device: Device{IP: "10.6.1.8"}}}, "10.1.1.5", "10.1.1.254")
	if len(targets) != 4 || targets[3].Group != Core {
		t.Fatalf("%+v", targets)
	}
	r := &Result{Recorders: []Recorder{{IP: rows[0].IP, Error: "credentials in unsafe fields should not be sent"}}, Checked: 1}
	b, _ := json.Marshal(Evidence(lanbench.ClientStatus{Target: "192.168.0.45", Result: &lanbench.Result{Protection: "192.168.0.45"}}, Status{Mode: "network", Report: r}))
	if strings.Contains(string(b), "192.168") || strings.Contains(string(b), rows[0].IP) || strings.Contains(string(b), "credentials") {
		t.Fatal("AI 证据泄漏原始字段")
	}
}

func TestNVRWizardIndependentCredentials(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		t.Run(map[bool]string{false: "both succeed", true: "one denies"}[rejected], func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			left := Device{IP: "10.1.1.2", Vendor: "hikvision", Kind: "NVR", Model: "NVR-1", MAC: "00:11:22:33:44:55", Serial: "recorder-A"}
			right := Device{IP: "10.1.1.3", Vendor: "dahua"}
			type attempt struct{ ip, user, password string }
			started := make(chan attempt, 2)
			concurrent := make(chan struct{})
			go func() {
				defer close(concurrent)
				// Wait for both inspections to begin, independent of the order of selection.
				calls := map[string]attempt{}
				for range 2 {
					select {
					case at := <-started:
						calls[at.ip] = at
					case <-ctx.Done():
						return
					}
				}
				if calls[left.IP] != (attempt{left.IP, "first", "first-pass"}) ||
					calls[right.IP] != (attempt{right.IP, "second", "second-pass"}) {
					t.Error("the selected recorders did not receive their own credentials")
				}
			}()
			var m Manager
			w := Work{
				Scope:    netip.MustParsePrefix("10.1.1.1/24"),
				Echo:     func(context.Context, string) Point { return Point{OK: true} },
				Discover: func(context.Context) ([]Device, error) { return []Device{left}, nil },
				Inspect: func(ctx context.Context, d Device, user, password string) Recorder {
					started <- attempt{d.IP, user, password}
					select {
					case <-concurrent:
					case <-ctx.Done():
						return Recorder{IP: d.IP, Error: "timeout"}
					}
					if rejected && d.IP == left.IP {
						return Recorder{IP: d.IP, Error: "设备拒绝鉴权，已跳过"}
					}
					return Recorder{IP: d.IP, Offline: 2}
				},
			}
			q := Input{Adapter: 3, Source: "10.1.1.1", Recorders: []Selection{
				{IP: left.IP, Vendor: left.Vendor, User: "first", Password: "first-pass", Discovered: true},
				{IP: right.IP, Vendor: right.Vendor, User: "second", Password: "second-pass"},
			}}
			found, err := m.Discover(ctx, q, w)
			if err != nil || len(found.Recorders) != 1 || found.Recorders[0].IP != left.IP || found.Recorders[0].Serial != left.Serial {
				t.Fatalf("device-only discovery returned %+v, %v", found, err)
			}
			if len(started) != 0 {
				t.Fatal("discovery attempted authentication")
			}
			rows, err := m.survey.resolve(q, w)
			if err != nil {
				t.Fatal(err)
			}
			report, err := pipeline(ctx, q, w, m.survey, rows, func(stage string) {
				if stage == "分段 Ping 对照" {
					cancel()
				}
			})
			if !errors.Is(err, context.Canceled) || len(report.Recorders) != 2 || report.Recorders[1].Error != "" {
				t.Fatalf("report=%+v error=%v", report, err)
			}
			checks := 2
			if rejected {
				checks--
			}
			if (report.Recorders[0].Error != "") != rejected || report.Checked != checks {
				t.Fatalf("report=%+v", report)
			}
			for _, action := range report.Actions {
				if strings.Contains(action, "0 块异常硬盘") || strings.Contains(action, "0 路离线通道") {
					t.Fatal("zero-count fault was included")
				}
			}
		})
	}
}

func TestNVRWizardRejectsDuplicateAndConflictedTargets(t *testing.T) {
	scope := netip.MustParsePrefix("10.1.1.1/24")
	w := Work{Scope: scope}
	addr := "10.1.1.2"
	q := Input{Recorders: []Selection{{IP: addr, Vendor: "hikvision", User: "test", Password: "pass"}}}
	conflict := summarizeSurvey(scope, []Device{{IP: addr, Conflict: true}})
	if _, err := conflict.resolve(q, w); err == nil {
		t.Fatal("conflicting IP accepted")
	}
	q.Recorders = append(q.Recorders, q.Recorders[0])
	if _, err := (surveySnapshot{}).resolve(q, w); err == nil {
		t.Fatal("duplicate IP accepted")
	}
}
