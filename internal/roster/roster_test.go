package roster

import (
	"fmt"
	"strings"
	"testing"
)

func TestTwentyPointsAndSeparateMedia(t *testing.T) {
	var text strings.Builder
	text.WriteString("\ufeff完整序列号\tIP\t点位名\r\n")
	var devices []Device
	media := map[string]bool{}
	for n := 1; n <= 20; n++ {
		ip := fmt.Sprintf("192.0.2.%d", n)
		serial := fmt.Sprintf("SERIAL-%d", n)
		fmt.Fprintf(&text, "%s\t%s\t点位%d\r\n", serial, ip, n)
		if n >= 16 && n <= 18 {
			continue
		}
		if n >= 19 {
			serial = "different-" + serial
		}
		devices = append(devices, Device{IP: ip, Serial: serial})
		media[ip] = n <= 10
	}
	devices = append(devices, Device{IP: "192.0.2.250", Serial: "extra"})
	points, err := Parse(text.String())
	if err != nil {
		t.Fatal(err)
	}
	r := Compare(points, devices, media)
	count := map[string]int{}
	unchecked := 0
	for _, row := range r.Rows {
		count[row.State]++
		if row.State == "已匹配" && !row.Media {
			unchecked++
		}
	}
	if len(r.Rows) != 20 || count["已匹配"] != 15 || count["未发现"] != 3 || count["身份冲突"] != 2 || unchecked != 5 || len(r.Extra) != 1 || devices[r.Extra[0]].Serial != "extra" {
		t.Fatalf("counts %v, media %d, extras %v", count, unchecked, r.Extra)
	}
}

func TestCSVQuotedAndConflictingIdentifiers(t *testing.T) {
	ps, err := Parse("\ufeffIP,序列号,点位名\r\n192.0.2.2,X,\"门岗,北\"\r\n")
	if err != nil || len(ps) != 1 || ps[0].Name != "门岗,北" {
		t.Fatal(err, ps)
	}
	ds := []Device{{IP: "192.0.2.2", Serial: "X", Name: "门厅"}, {IP: "192.0.2.2", Serial: "Y", Name: "门厅"}}
	r := Compare(ps, ds, map[string]bool{"192.0.2.2": true})
	if r.Rows[0].State != "身份冲突" || r.Rows[0].Media || len(r.Extra) != 0 {
		t.Fatal(r)
	}
	r = Compare([]Point{{Serial: "X"}}, ds, map[string]bool{"192.0.2.2": true})
	if r.Rows[0].State != "已匹配" || r.Rows[0].Media || len(r.Extra) != 1 {
		t.Fatal(r)
	}
	r = Compare([]Point{{Lookup: "门厅"}}, ds, nil)
	if r.Rows[0].State != "身份冲突" {
		t.Fatal(r)
	}
	for _, bad := range []string{"IP,IP\na,b", "IP\n192.0.3.999", "ip,序列号\n192.0.2.2,\"bad"} {
		if _, e := Parse(bad); e == nil {
			t.Fatal("accepted", bad)
		}
	}
	r = Compare([]Point{{Serial: "X"}, {Lookup: "X"}}, ds, nil)
	if r.Rows[0].State != "身份冲突" || r.Rows[1].State != "身份冲突" {
		t.Fatal(r)
	}
}

func TestOneMACReportsMultipleSerials(t *testing.T) {
	d := Device{IP: "192.0.2.2", MAC: "02:00:00:00:00:01", ConflictingSerials: []string{"A", "B"}}
	for _, p := range []Point{{IP: d.IP}, {Serial: "A"}, {Lookup: "B"}} {
		r := Compare([]Point{p}, []Device{d}, map[string]bool{d.IP: true})
		if r.Rows[0].State != "身份冲突" || r.Rows[0].DeviceIndex >= 0 || r.Rows[0].Media || len(r.Extra) != 0 {
			t.Fatal(p, r)
		}
	}
}
