package api

import (
	"testing"

	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

func TestAutomaticCapturesRetentionAndDeletion(t *testing.T) {
	s, call := makeFabric(t)
	defer s.Close()
	_, gen := s.store.Snapshot()
	var first string
	for i := 0; i < 53; i++ {
		if err := s.observeFabricSurvey(gen, []site.Device{{IP: "192.168.2.8", State: "up"}}, "scan", "192.168.2.0/24", network.Report{
			Devices: []network.Device{{IP: "192.168.2.8", State: "online"}, {IP: "192.168.2.9", State: "flapping"}},
		}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = s.fabric.survey.ID
		}
	}
	p, _ := s.store.Snapshot()
	if len(p.Scans) != 50 || p.Scans[0].ID == first || p.Scans[49].ID != s.fabric.survey.ID ||
		p.Scans[49].Devices[1].State != "flapping" || len(p.Assets) != 1 {
		t.Fatal("bad persisted scan retention or data")
	}
	if _, err := call("delete-capture", `{"siteId":"default","sampleId":"`+p.Scans[49].ID+`"}`); err != nil {
		t.Fatal(err)
	}
	if err := s.observeFabricSurvey(gen, nil, "scan", "192.168.2.0/24", network.Report{Devices: []network.Device{{IP: "192.168.2.8", State: "unknown"}}}); err != nil {
		t.Fatal(err)
	}
	p, _ = s.store.Snapshot()
	if len(p.Scans) != 49 {
		t.Fatal("unknown-only scan was saved or delete did not persist")
	}
}
