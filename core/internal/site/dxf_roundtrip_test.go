package site

import (
	"bytes"
	"os"
	"reflect"
	"testing"
)

func TestMobileDXFMapRoundTrip(t *testing.T) {
	raw, err := os.ReadFile("testdata/mobile-dxf.netpulse.json")
	if err != nil {
		t.Fatal(err)
	}
	p, err := Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Import(p); err != nil {
		t.Fatal(err)
	}
	again, err := Decode(bytes.NewReader(store.Export()))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Map, again.Map) || p.Map.CAD == nil || len(p.Map.CAD.Shapes) != 6 || len(p.Map.Pins) != 1 {
		t.Fatal("DXF 图元、可见图层或标点在交接过程中发生变化")
	}
}
