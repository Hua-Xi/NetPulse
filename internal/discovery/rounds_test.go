package discovery

import (
	"context"
	"fmt"
	"testing"
)

func TestMergePreservesDeviceAndInterfaceIdentity(t *testing.T) {
	a := Result{Index: 1, Rounds: 1, Devices: []Device{{IP: "10.0.0.2", Hits: 1, Model: "camera", Protocols: []string{"SADP"}}}}
	b := Result{Index: 1, Rounds: 1, Devices: []Device{{IP: "10.0.0.2", MAC: "00:01:02:03:04:05", Hits: 1, Protocols: []string{"ONVIF"}}}}
	m := Merge(a, b)
	if m.Rounds != 2 || len(m.Devices) != 1 || m.Devices[0].Hits != 2 || m.Devices[0].Model != "camera" || len(m.Devices[0].Protocols) != 2 || a.Devices[0].Hits != 1 {
		t.Fatal(m)
	}
	b.Devices[0].MAC = "00:01:02:03:04:07"
	m = Merge(m, b)
	if len(m.Devices) != 2 || m.Rounds != 3 {
		t.Fatal(m)
	}
	b.Index = 2
	if m = Merge(m, b); len(m.Devices) != 1 || m.Rounds != 1 {
		t.Fatal(m)
	}
	if _, e := Rounds(context.Background(), Config{Rounds: 6}, nil); e == nil {
		t.Fatal("round cap")
	}
}

func TestTwoAddressesOneRoundOneHit(t *testing.T) {
	r := Result{Rounds: 1, Index: 4, Devices: []Device{{IP: "10.0.0.11", MAC: "00:01:02:03:04:05", Hits: 1}, {IP: "10.0.0.12", MAC: "00:01:02:03:04:05", Hits: 1}}}
	v := Merge(Result{}, r)
	if len(v.Devices) != 1 || v.Devices[0].Hits != 1 || v.Rounds != 1 {
		t.Fatal(v)
	}
}

func TestSADPRotatingAbsencesAcrossCameraGroup(t *testing.T) {
	var total Result
	for round := 0; round < 5; round++ {
		r := Result{Index: 17, Rounds: 1}
		for i := 1; i <= 60; i++ {
			if i%5 == round {
				continue
			}
			body := fmt.Sprintf("<ProbeMatch><DeviceDescription>Fixture-%d</DeviceDescription><IPv4Address>192.0.2.%d</IPv4Address><MAC>02-00-00-00-00-%02X</MAC></ProbeMatch>", i, i, i)
			ds := Parse("SADP", []byte(body), "127.0.0.1")
			if len(ds) != 1 {
				t.Fatal(i, round)
			}
			ds[0].Hits = 1
			r.Devices = append(r.Devices, ds[0], ds[0])
		}
		total = Merge(total, r)
	}
	if len(total.Devices) != 60 || total.Rounds != 5 {
		t.Fatal(len(total.Devices), total.Rounds)
	}
	for _, d := range total.Devices {
		if d.Hits != 4 {
			t.Fatal(d)
		}
	}
}
