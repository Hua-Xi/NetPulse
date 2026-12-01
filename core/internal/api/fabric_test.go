package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestScanUsesPriorOnlineAssetsAndCaptures(t *testing.T) {
	p := site.Package{
		Assets: []site.Asset{
			{Device: site.Device{IP: "192.0.2.1", State: "up"}},
			{Device: site.Device{IP: "192.0.2.2", State: "neighbor"}},
		},
		Scans: []site.Scan{{Devices: []site.Device{
			{IP: "192.0.2.1", State: "online"},
			{IP: "192.0.2.3", State: "online"},
			{IP: "192.0.2.4", State: "flapping"},
			{IP: "192.0.2.5", State: "down"},
		}}},
	}
	if got, want := knownScanIPs(p), []string{"192.0.2.1", "192.0.2.3"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("known IPs = %v, want %v", got, want)
	}
}

func TestFlappingSurveyIsCapturedWithoutOverwritingLastSeen(t *testing.T) {
	s, call := makeFabric(t)
	_, gen := s.store.Snapshot()
	report := network.Report{Devices: []network.Device{{IP: "192.0.2.20", State: "online"}}}
	observed := []site.Device{{IP: "192.0.2.20", State: "up"}}
	if err := s.observeFabricSurvey(gen, observed, "scan", "192.0.2.20/32", report); err != nil {
		t.Fatal(err)
	}
	before := s.fabric.survey.ID
	capture := func(id string) {
		t.Helper()
		if _, err := call("capture", `{"siteId":"default","sampleId":"`+id+`"}`); err != nil {
			t.Fatal(err)
		}
	}
	capture(before)
	initial, _ := s.store.Snapshot()
	report.Devices[0].State = "flapping"
	if err := s.observeFabricSurvey(gen, nil, "scan", "192.0.2.20/32", report); err != nil {
		t.Fatal(err)
	}
	after := s.fabric.survey.ID
	capture(after)
	current, _ := s.store.Snapshot()
	if len(current.Scans) != 2 || current.Scans[1].Devices[0].State != "flapping" ||
		!reflect.DeepEqual(current.Assets, initial.Assets) {
		t.Fatal("capture lost the flapping state or changed the last known online record")
	}
	delta, err := call("compare", `{"siteId":"default","before":"`+before+`","after":"`+after+`"}`)
	jsonDelta, _ := json.Marshal(delta)
	if err != nil || !strings.Contains(string(jsonDelta), "疑似休眠/抖动") ||
		!strings.Contains(string(jsonDelta), `"ip":"192.0.2.20"`) {
		t.Fatalf("invalid comparison: %s, %v", jsonDelta, err)
	}
}

func makeFabric(t *testing.T) (*Server, func(string, string) (any, error)) {
	t.Helper()
	store, e := site.Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	s := New("127.0.0.1:8074", "fixture", store)
	return s, func(op, body string) (any, error) {
		return s.handleFabric(httptest.NewRequest("POST", "/api/fabric/"+op, strings.NewReader(body)), op)
	}
}

func TestFabricSnapshotScopeAndIsolation(t *testing.T) {
	s, api := makeFabric(t)
	_, gen := s.store.Snapshot()
	report := network.Report{Devices: []network.Device{{IP: "10.1.0.1", MAC: "02:00:00:00:01:01", State: "online"}, {IP: "10.1.0.2", State: "unknown"}}}
	if e := s.observeFabricSurvey(gen, []site.Device{{IP: "10.1.0.1", State: "up"}}, "scan", "10.1.0.0/30", report); e != nil {
		t.Fatal(e)
	}
	sample := s.fabric.survey.ID
	body := `{"siteId":"default","sampleId":"` + sample + `"}`
	for i := 0; i < 2; i++ {
		if _, e := api("capture", body); e != nil {
			t.Fatal(e)
		}
	}
	p, _ := s.store.Snapshot()
	if len(p.Scans) != 1 || p.Scans[0].Scope != "10.1.0.0/30" || len(p.Scans[0].Devices) != 2 {
		t.Fatal("replay duplicated capture or lost coverage", p.Scans)
	}
	if _, e := api("save-graph", `{"siteId":"default"}`); e != nil {
		t.Fatal(e)
	}
	p, _ = s.store.Snapshot()
	p.Project.ID = "another"
	p.Scans = nil
	if e := s.store.Import(p); e != nil {
		t.Fatal(e)
	}
	if _, e := api("capture", body); e == nil {
		t.Fatal("saved old scan under new project")
	}
	if _, e := api("capture", strings.Replace(body, "default", "another", 1)); e == nil {
		t.Fatal("old capture id reused")
	}
	if e := s.observeFabricSurvey(gen, []site.Device{{IP: "10.1.0.4", State: "up"}}, "scan", "10.1.0.0/30", report); e == nil {
		t.Fatal("accepted late scan after importing another project")
	}
	if _, e := api("trace", `{"siteId":"another","target":"02:00:00:00:00:22","peers":[]}`); e == nil {
		t.Fatal("implicit target trace")
	}
}
func TestPowerTicketScopeExpiryAndSecrets(t *testing.T) {
	s, api := makeFabric(t)
	_, gen := s.store.Snapshot()
	s.fabric.selectGeneration(gen)
	k := powerPort{"10.1.2.3", "2c", "1", "6"}
	s.fabric.audited[k] = time.Now().Add(time.Minute)
	base := `"siteId":"default","target":"10.1.2.3","version":"2c","group":"1","port":"6"`
	if _, e := api("poe-preview", "{"+strings.Replace(base, `"6"`, `"8"`, 1)+"}"); e == nil {
		t.Fatal("unobserved port granted")
	}
	v, e := api("poe-preview", "{"+base+"}")
	if e != nil {
		t.Fatal(e)
	}
	ticket := v.(map[string]string)["ticket"]
	req := func(port, confirmed string) string {
		return "{" + strings.Replace(base, `"6"`, port, 1) + `,"confirmed":` + confirmed + `,"ticket":"` + ticket + `","community":"only-for-fixture"}`
	}
	if _, e = api("poe-cycle", req(`"6"`, "false")); e == nil {
		t.Fatal("unconfirmed write accepted")
	}
	if _, e = api("poe-cycle", req(`"9"`, "true")); e == nil {
		t.Fatal("swapped port accepted")
	}
	// Consume a valid ticket without network activity by cancelling before the call.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest("POST", "/api/fabric/poe-cycle", strings.NewReader(req(`"6"`, "true"))).WithContext(ctx)
	if _, e = s.handleFabric(r, "poe-cycle"); e == nil {
		t.Fatal("cancellation reported success")
	}
	if _, e = api("poe-cycle", req(`"6"`, "true")); e == nil || !strings.Contains(e.Error(), "确认") {
		t.Fatal("ticket remained reusable")
	}
	raw, _ := json.Marshal(s.store.Export())
	if strings.Contains(string(raw), "only-for-fixture") || strings.Contains(string(raw), ticket) {
		t.Fatal("secret or ticket in handoff")
	}
}

func TestDiscoveredRolesReachLiveSiteAndBaseline(t *testing.T) {
	s, api := makeFabric(t)
	if err := s.net.SetNative(network.Links{Interfaces: []network.Interface{{Name: "lan", IP: "10.9.1.5", Prefix: 24, Gateway: "10.9.1.1"}}}); err != nil {
		t.Fatal(err)
	}
	report := network.Report{Devices: []network.Device{{IP: "10.9.1.11", Name: "NVR-4108", Kind: "录像机", State: "online"}, {IP: "10.9.1.12", Name: "IPC-42", Kind: "摄像机", State: "online"}}}
	_, gen := s.store.Snapshot()
	if err := s.observeFabricSurvey(gen, []site.Device{{IP: "10.9.1.11", State: "up"}, {IP: "10.9.1.12", State: "up"}}, "discover", "10.9.1.5", report); err != nil {
		t.Fatal(err)
	}
	if _, err := api("capture", `{"siteId":"default","sampleId":"`+s.fabric.survey.ID+`"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := api("save-graph", `{"siteId":"default"}`); err != nil {
		t.Fatal(err)
	}
	p, _ := s.store.Snapshot()
	if p.Assets[1].Device.Kind != "摄像机" || p.Scans[0].Devices[0].Kind != "录像机" || p.Graph.Nodes["ip/10.9.1.12"].Parent != "ip/10.9.1.11" {
		t.Fatal("classified discovery did not reach site and graph")
	}
}

func TestKnownScanIPsRespectLatestStateAcrossOverlappingScopes(t *testing.T) {
	mk := func(ip, state string) site.Device { return site.Device{IP: ip, State: state} }
	p := site.Package{Assets: []site.Asset{{Seen: "2026-01-01T00:00:00Z", Device: mk("10.0.0.1", "up")}, {Seen: "2026-01-03T00:00:00Z", Device: mk("10.0.0.2", "online")}}, Scans: []site.Scan{
		{Time: "2026-01-04T00:00:00Z", Devices: []site.Device{mk("10.0.0.1", "flapping"), mk("10.0.0.2", "flapping"), mk("10.0.0.3", "flapping")}},
		{Time: "2026-01-02T00:00:00Z", Devices: []site.Device{mk("10.0.0.1", "down"), mk("10.0.0.2", "unknown")}},
	}}
	if got := knownScanIPs(p); !reflect.DeepEqual(got, []string{"10.0.0.2"}) {
		t.Fatal(got)
	}
}
