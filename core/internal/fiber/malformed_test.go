package fiber

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCorruptKnownBlocks(t *testing.T) {
	original := fixture(true, 24)
	offset := func(name string) int { return bytes.LastIndex(original, []byte(name+"\x00")) + len(name) + 1 }
	for _, tc := range []struct {
		name   string
		off    int
		modify []byte
	}{
		{"event-count", offset("KeyEvents"), []byte{255, 255}},
		{"missing-scale", offset("DataPts") + 10, []byte{0, 0}},
		{"group-length", offset("DataPts") + 6, []byte{255, 255, 255, 255}},
		{"zero-index", offset("FxdParams") + 28, []byte{0, 0, 0, 0}},
		{"zero-spacing", offset("FxdParams") + 20, []byte{0, 0, 0, 0}},
		{"unknown-map-version", 4, []byte{1, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := bytes.Clone(original)
			copy(v[tc.off:], tc.modify)
			if _, e := ParseSOR(bytes.NewReader(v)); e == nil {
				t.Fatal("accepted damaged field")
			}
		})
	}
	// A missing string terminator must not be found by reading into the following block.
	v := bytes.Clone(original)
	v[offset("SupParams")+len("Meter\x00Q6\x00serial\x00module\x00id\x001.0\x00")] = 'X'
	if _, e := ParseSOR(bytes.NewReader(v)); e == nil {
		t.Fatal("missing terminator")
	}
}

func TestDataScaleGroups(t *testing.T) {
	var w bin
	w.u32(4)
	w.u16(2)
	w.u32(2)
	w.u16(1000)
	w.u16(1000)
	w.u16(2000)
	w.u32(2)
	w.u16(2000)
	w.u16(3000)
	w.u16(4000)
	var tr Trace
	if e := readPoints(&tr, w.Bytes(), 1, 4); e != nil {
		t.Fatal(e)
	}
	for i, want := range []float64{7, 6, 2, 0} {
		if tr.Points[i].DB != want {
			t.Fatal(tr.Points)
		}
	}
	if crc16([]byte("123456789")) != 0x29b1 {
		t.Fatal("checksum")
	}
}

func FuzzParseSOR(f *testing.F) {
	f.Add(fixture(true, 25))
	f.Add(fixture(false, 26))
	f.Add(binary.LittleEndian.AppendUint32(nil, 0xffffffff))
	f.Fuzz(func(t *testing.T, b []byte) {
		v, e := ParseSOR(bytes.NewReader(b))
		if e == nil && len(v.Points) > maxPoints {
			t.Fatal("sample limit")
		}
	})
}
