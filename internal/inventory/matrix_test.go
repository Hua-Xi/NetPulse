package inventory

import (
	"encoding/csv"
	"netpulse/internal/scanner"
	"strings"
	"testing"
)

func TestAttendanceMatrix(t *testing.T) {
	h := func(ip, mac, state string) scanner.Host {
		return scanner.Host{Address: ip, MAC: mac, Name: "<script>alert(1)</script>", State: "up", Services: []scanner.Service{{Protocol: "tcp", Port: 80, State: state}}}
	}
	a := h("10.0.0.1", "00:11:22:33:44:55", "open")
	b := h("10.0.0.3", "00:11:22:33:44:55", "closed")
	c := h("10.0.0.1", "00:11:22:33:44:66", "open")
	d := h("10.0.0.2", "00:11:22:33:44:77", "open")
	reps := []scanner.Report{{ID: "3", Time: "3", Hosts: []scanner.Host{b, c}}, {ID: "1", Time: "1", Hosts: []scanner.Host{a, d}}, {ID: "2", Time: "2", Hosts: []scanner.Host{c}}}
	m, e := Attendance(reps, []Asset{{Key: Key(a), Name: "=test"}})
	if e != nil || len(m.Rows) != 3 || m.Columns[0].ID != "1" || m.Counts["变更"] != 2 || m.Counts["新增"] != 1 || m.Counts["消失"] != 1 || m.Counts["部分缺席"] != 3 {
		t.Fatal(m, e)
	}
	for _, r := range m.Rows {
		if r.Key == Key(a) && (!strings.Contains(r.Cells[2].Detail, "IP") || !strings.Contains(r.Cells[2].Detail, "端口")) {
			t.Fatal(r)
		}
	}
	bts, e := ExportMatrix(m, "csv")
	if e != nil {
		t.Fatal(e)
	}
	rows, e := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(bts), "\ufeff"))).ReadAll()
	if e != nil || len(rows) != 4 || !strings.Contains(string(bts), "'=test") {
		t.Fatal(e, rows)
	}
	bts, e = ExportMatrix(m, "html")
	if e != nil || strings.Contains(string(bts), "<script>") {
		t.Fatal(string(bts), e)
	}
	for _, bad := range [][]scanner.Report{nil, {reps[0], reps[0]}, make([]scanner.Report, 9)} {
		if _, e := Attendance(bad, nil); e == nil {
			t.Fatal("invalid snapshot selection")
		}
	}
}
