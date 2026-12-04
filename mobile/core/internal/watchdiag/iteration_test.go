// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"testing"

	"netpulse.mobile/internal/nvrmetrics"
)

func TestCrossSurveyMergedWithLocalRecorders(t *testing.T) {
	local := netip.MustParsePrefix("10.1.1.10/24")
	a := Device{IP: "10.1.1.21", Vendor: "海康", Kind: "录像机"}
	b := Device{IP: "10.2.1.32", Vendor: "大华", Kind: "录像机", Cross: true, Model: "NVR-32"}
	c := Device{IP: "10.3.1.40", Vendor: "hikvision", Kind: "录像机"}
	m := Manager{}
	survey, err := m.Discover(context.Background(), Input{Cross: true}, Work{
		Scope: local, Discover: func(context.Context) ([]Device, error) { return []Device{a, c}, nil },
		Extend: func(context.Context, Input) (CrossResult, error) {
			return CrossResult{Devices: []Device{b}, Candidates: []string{"10.2.1.0/24"}}, nil
		},
	})
	if err != nil || len(survey.Recorders) != 2 || survey.Recorders[0].Cross || !survey.Recorders[1].Cross || survey.Recorders[1].Model != "NVR-32" {
		t.Fatalf("cross survey %+v, %v", survey, err)
	}
	if got := candidateNetworks(local, []string{"10.2.1.32", "10.2.1.0/24", "0.0.0.0/0", "8.8.8.8", "10.1.1.25"}); !slices.Equal(got, []string{"10.2.1.0/24"}) {
		t.Fatalf("candidates %+v", got)
	}
}

func TestCameraReconciliation(t *testing.T) {
	scope := netip.MustParsePrefix("10.2.3.1/24")
	cam := func(ip, kind string) ObservedDevice { return ObservedDevice{IP: ip, Kind: kind} }
	observed := []ObservedDevice{cam("10.2.3.2", "IPC"), cam("10.2.3.3", "海康摄像机"), cam("10.2.3.4", "Windows 主机"), cam("10.2.3.5", "交换机"), cam("10.2.3.6", "网络打印机"), cam("10.2.3.12", "摄像机")}
	observed[5].Open = []int{9100}
	stream := func(ip, id string) nvrmetrics.Stream { return nvrmetrics.Stream{IP: ip, ID: id} }
	recorders := []Recorder{
		{IP: "10.2.3.41", OnlineChannels: []string{"5", "9"}, Streams: nvrmetrics.Summary{Streams: []nvrmetrics.Stream{
			stream("10.2.3.2", "5"), stream("10.2.3.2", "5"), stream("10.2.3.19", "9"),
		}}},
		{IP: "10.2.3.42", Streams: nvrmetrics.Summary{Streams: []nvrmetrics.Stream{stream("10.2.3.2", "12"), stream("10.2.3.18", "1")}}},
		{IP: "10.2.3.43", Error: "拒绝鉴权", Streams: nvrmetrics.Summary{Streams: []nvrmetrics.Stream{stream("10.2.3.3", "5")}}},
	}
	old := []Sight{{cam("10.2.3.18", "摄像机"), "2026-12-04T09:00:00Z"}, {cam("10.2.3.19", "摄像机"), "2026-12-04T09:00:00Z"}, {cam("10.2.4.8", "摄像机"), "2026-12-04T09:00:00Z"}}
	r := reconcile(scope, observed, recorders, old)
	if !r.Covered || len(r.Repeated) != 1 || len(r.Repeated[0].Mounts) != 2 || len(r.Missing) != 1 || r.Missing[0].Device.IP != "10.2.3.18" || len(r.Unlisted) != 1 || r.Unlisted[0].IP != "10.2.3.3" {
		t.Fatalf("%+v", r)
	}
	if empty := reconcile(scope, observed, nil, nil); empty.Covered || len(empty.Unlisted) != 0 {
		t.Fatalf("false coverage: %+v", empty)
	}
}

func TestNVRShortRTSPPolicy(t *testing.T) {
	small := Recorder{IP: "10.2.3.50", Online: 2, OnlineChannels: []string{"1", "4"}}
	large := Recorder{Online: 17, OnlineChannels: make([]string, 17)}
	for i := range large.OnlineChannels {
		large.OnlineChannels[i] = "1"
	}
	if plan := samplingPlan(large, ""); len(plan) != 0 {
		t.Fatal(plan)
	}
	if plan := samplingPlan(large, "first8"); len(plan) != 8 {
		t.Fatal(plan)
	}
	calls := 0
	selection := selectedRecorder{device: Device{IP: small.IP, Vendor: "hikvision"}, user: "nvr-user", password: "nvr-pass"}
	collectSamples(context.Background(), &small, selection, "", func(ctx context.Context, d Device, id, user, password string, seconds int) (float64, float64, error) {
		calls++
		url, err := StreamURL(d, id)
		if err != nil || url != "rtsp://10.2.3.50:554/Streaming/Channels/101" || user != "nvr-user" || password != "nvr-pass" || seconds != 2 {
			t.Fatalf("wrong channel or sample settings: %s %v", url, err)
		}
		return 0, 0, ErrSampleDenied
	})
	if calls != 1 || small.SampleNotice != ErrSampleDenied.Error() {
		t.Fatalf("auth did not stop the remaining channels: %d %+v", calls, small)
	}
	collectSamples(context.Background(), &small, selection, "4", func(context.Context, Device, string, string, string, int) (float64, float64, error) {
		return 2400, 25, nil
	})
	if len(small.Streams.Streams) != 1 || small.Streams.Streams[0].SampleKbps != 2400 || small.Streams.Streams[0].LiveKbps != 0 {
		t.Fatalf("%+v", small)
	}
	if _, e := StreamURL(selection.device, "/foo"); e == nil || errors.Is(e, ErrSampleDenied) {
		t.Fatal("invalid channel accepted")
	}
}
