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
