package discovery

import "testing"

func TestArrivalHardwareAndAmbiguity(t *testing.T) {
	a := Identity{IP: "192.0.2.64", MAC: "02:00:00:00:00:01", Serial: "A"}
	moved := a
	moved.IP = "192.0.2.65"
	serialOnly := moved
	serialOnly.MAC = ""
	if label := ArrivalLabels([]Identity{a}, nil, []Identity{serialOnly})[serialOnly.Key()]; label != "地址变化" {
		t.Fatal(label)
	}
	clash := a
	clash.MAC = "02:00:00:00:00:02"
	if label := ArrivalLabels([]Identity{a}, nil, []Identity{clash})[clash.Key()]; label != "身份待核对" {
		t.Fatal(label)
	}
	if labels := ArrivalLabels(nil, nil, []Identity{a, clash}); labels[a.Key()] != "身份待核对" || labels[clash.Key()] != "身份待核对" {
		t.Fatal(labels)
	}
	anonymous := Identity{IP: a.IP}
	if label := ArrivalLabels([]Identity{anonymous}, nil, []Identity{a})[a.Key()]; label != "身份待核对" {
		t.Fatal(label)
	}
}
func TestMergeKeepsIPOnlyEvidenceSeparateAtCollidingIP(t *testing.T) {
	a := Device{IP: "192.0.2.64", MAC: "02:00:00:00:00:01", Serial: "A", Protocols: []string{"SADP"}}
	b := a
	b.MAC = "02-00-00-00-00-02"
	b.Serial = "B"
	unknown := Device{IP: a.IP, Protocols: []string{"Ping"}}
	for _, rows := range [][]Device{{a, b, unknown}, {unknown, a, b}, {b, unknown, a}} {
		v := Merge(Result{}, Result{Index: 2, Rounds: 1, Devices: rows})
		if len(v.Devices) != 3 {
			t.Fatal(v)
		}
		for _, d := range v.Devices {
			if len(d.Protocols) != 1 || d.MAC != "" && d.Protocols[0] == "Ping" {
				t.Fatal(d)
			}
		}
	}
}
func TestBatchScopeIncludesModeNICAndRange(t *testing.T) {
	c := Config{Index: 9989, Seconds: 3, Rounds: 2}
	ad := Adapter{Index: 9989, Name: "Test", Prefixes: []string{"192.0.2.5/24", "198.51.100.6/24"}}
	scope := BatchScope(c, []Adapter{ad})
	ad.Prefixes[0], ad.Prefixes[1] = ad.Prefixes[1], ad.Prefixes[0]
	if scope != BatchScope(c, []Adapter{ad}) {
		t.Fatal("order dependent scope")
	}
	fn := func(c Config, a Adapter) {
		if scope == BatchScope(c, []Adapter{a}) {
			t.Fatal("unexpectedly comparable", c, a)
		}
	}
	mode := c
	mode.Passive = true
	fn(mode, ad)
	other := ad
	other.Name = "Ethernet"
	fn(c, other)
	other = ad
	other.Prefixes = []string{"198.51.100.6/24"}
	fn(c, other)
}

func TestInconsistentSerialFromOneMACIsNeverConfident(t *testing.T) {
	a := Device{IP: "192.0.2.64", MAC: "02:00:00:00:00:01", Serial: "FIRST", Protocols: []string{"SADP"}}
	b := a
	b.Serial = "SECOND"
	r := Merge(Result{}, Result{Index: 2, Rounds: 1, Devices: []Device{a, b}})
	if len(r.Devices) != 1 || r.Devices[0].Serial != "" || len(r.Devices[0].ConflictingSerials) != 2 {
		t.Fatal(r)
	}
	id := DeviceIdentity(r.Devices[0])
	if ArrivalLabels(nil, nil, []Identity{id})[id.Key()] != "身份待核对" {
		t.Fatal(id)
	}
	if ArrivalLabels([]Identity{id}, nil, []Identity{DeviceIdentity(a)})[DeviceIdentity(a).Key()] != "身份待核对" {
		t.Fatal("ambiguous baseline became reliable")
	}
}
