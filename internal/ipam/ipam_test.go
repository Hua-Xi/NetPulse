package ipam

import (
	"fmt"
	"netpulse/internal/inventory"
	"netpulse/internal/scanner"
	"testing"
)

func TestAddressMatrix(t *testing.T) {
	base := "192.0.2."
	notes := []Note{}
	for i := 1; i <= 216; i++ {
		notes = append(notes, Note{fmt.Sprint(base, i), "", true})
	}
	assets := []inventory.Asset{{Last: scanner.Host{Address: base + "217", MAC: "00:11:22:33:44:55"}}}
	m, e := Build(base+"17/24", base+"1", assets, nil, map[string]string{base + "217": "00:11:22:33:44:66"}, notes)
	if e != nil || len(m.Cells) != 254 || m.Used != 217 || !m.Warning || m.Cells[0].Status != "gateway" || m.Cells[216].Status != "conflict" || m.Free != 37 {
		t.Fatal(m.Used, m.Free, e)
	}
	m, _ = Build(base+"0/24", "", nil, nil, nil, notes[:215])
	if m.Warning {
		t.Fatal("early warning")
	}
	if _, e = Build(base+"0/25", "", nil, nil, nil, nil); e == nil {
		t.Fatal("accepted /25")
	}
}

func TestPreviouslySeenAddressRemainsOccupied(t *testing.T) {
	h := scanner.Host{Address: "192.0.2.42", State: "down"}
	old := h
	old.State = "up"
	m, e := Build("192.0.2.0/24", "", nil, []scanner.Report{{Hosts: []scanner.Host{h}}, {Hosts: []scanner.Host{old}}}, nil, nil)
	if e != nil || m.Cells[41].Status != "historical" {
		t.Fatal(e, m.Cells[41])
	}
}

func TestMatrixLocalAddressesAndCachedEvidence(t *testing.T) {
	m, e := Build("192.0.2.77/24", "", nil, []scanner.Report{{Hosts: []scanner.Host{
		{Address: "192.0.2.2", State: "flapping"},
		{Address: "192.0.2.9", State: "up", MAC: "02:00:00:00:00:01"},
	}}}, map[string]string{"192.0.2.5": "02:00:00:00:00:11", "192.0.2.9": "02:00:00:00:00:22"}, []Note{{IP: "192.0.2.7", Reserved: true}})
	if e != nil {
		t.Fatal(e)
	}
	protectInterfaces(&m, []string{"192.0.2.7", "192.0.2.9", "192.0.2.11", "192.0.2.11", "198.51.100.200"}, map[string]bool{"192.0.2.1": true})
	for i, want := range map[int]string{1: "gateway", 2: "historical", 3: "free", 5: "neighbor", 7: "local", 9: "conflict", 11: "local"} {
		if got := m.Cells[i-1].Status; got != want {
			t.Errorf("%d: got %s wanted %s", i, got, want)
		}
	}
	if !m.Cells[6].Reserved || m.Used != 6 || m.Free != 248 {
		t.Fatal(m.Used, m.Free, m.Cells[6])
	}
}
