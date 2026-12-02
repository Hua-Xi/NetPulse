package snmpaudit

import (
	"context"
	"testing"
)

func TestRuijieWattsRequireOperationalPortSensor(t *testing.T) {
	const s = "1.3.6.1.2.1.99.1.1.1."
	types := column{}
	scale := column{}
	value := column{}
	op := column{}
	precision := column{}
	for _, i := range []string{"1", "2", "3", "4"} {
		types[i] = signed(6)
		scale[i] = signed(8)
		value[i] = signed(5600)
		op[i] = signed(1)
		precision[i] = signed(0)
	}
	op["2"] = signed(2)
	tbl := tables{s + "1": types, s + "2": scale, s + "3": precision, s + "4": value, s + "5": op, "1.3.6.1.2.1.47.1.1.1.1.7": {"1": {tag: 4, b: []byte("PoE port 11")}, "2": {tag: 4, b: []byte("PoE port 12")}, "3": {tag: 4, b: []byte("chassis power")}, "4": {tag: 4, b: []byte("Tx GigabitEthernet1/0/7")}}}
	r, err := readPoE(context.Background(), func(_ context.Context, oid string) (column, error) { return tbl[oid], nil }, "1.3.6.1.4.1.4881.1")
	if err != nil || len(r.Ports) != 1 || r.Ports[0].Watts == nil || *r.Ports[0].Watts != 5.6 || r.Ports[0].Port != "port 11" {
		t.Fatal(r, err)
	}
}
