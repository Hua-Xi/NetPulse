package fiber

import (
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"strings"
	"testing"
)

type fixtureBlock struct {
	name string
	data []byte
}
type bin struct{ bytes.Buffer }

func (b *bin) u16(v int)    { binary.Write(&b.Buffer, binary.LittleEndian, uint16(v)) }
func (b *bin) u32(v int)    { binary.Write(&b.Buffer, binary.LittleEndian, uint32(v)) }
func (b *bin) str(s string) { b.WriteString(s); b.WriteByte(0) }
func fixture(v2 bool, n int) []byte {
	var gen, sup, fx, ke, dp, m, data bin
	gen.WriteString("EN")
	gen.str("link1")
	gen.str("A")
	if v2 {
		gen.u16(652)
	}
	gen.u16(1550)
	gen.str("A")
	gen.str("B")
	gen.str("")
	gen.WriteString("BC")
	gen.u32(0)
	if v2 {
		gen.u32(0)
	}
	gen.str("test")
	gen.str("")
	for _, v := range []string{"Meter", "Q6", "serial", "module", "id", "1.0", ""} {
		sup.str(v)
	}
	fx.u32(1234)
	fx.WriteString("mt")
	fx.u16(15500)
	fx.u32(0)
	if v2 {
		fx.u32(0)
	}
	fx.u16(1)
	fx.u16(100)
	fx.u32(500000)
	fx.u32(n)
	fx.u32(150000)
	if v2 {
		fx.Write(make([]byte, 26))
	} else {
		fx.Write(make([]byte, 20))
	}
	fx.u16(200)
	fx.u16(40000)
	fx.u16(3000)
	if v2 {
		fx.WriteString("ST")
		fx.Write(make([]byte, 16))
	}
	ke.u16(2)
	for i, code := range []string{"0F9999LS", "1E9999LS"} {
		ke.u16(i + 1)
		ke.u32((i + 1) * 50000)
		ke.u16(300)
		ke.u16(500)
		ke.u32(-43000)
		ke.WriteString(code)
		if v2 {
			ke.Write(make([]byte, 20))
		}
		ke.str("")
	}
	ke.u32(2200)
	ke.u32(0)
	ke.u32(100000)
	ke.u16(20000)
	ke.u32(0)
	ke.u32(100000)
	dp.u32(n)
	dp.u16(1)
	dp.u32(n)
	dp.u16(1000)
	for i := 0; i < n; i++ {
		val := 3000
		if i == n/3 {
			val = 200
		}
		if i == n/2 {
			val = 5100
		}
		dp.u16(val)
	}
	ver := 100
	if v2 {
		ver = 200
		m.str("Map")
	}
	blocks := []fixtureBlock{{"GenParams", gen.Bytes()}, {"SupParams", sup.Bytes()}, {"FxdParams", fx.Bytes()}, {"KeyEvents", ke.Bytes()}, {"DataPts", dp.Bytes()}, {"Cksum", []byte{0, 0}}}
	var dir bin
	for _, p := range blocks {
		var raw bin
		if v2 {
			raw.str(p.name)
		}
		raw.Write(p.data)
		dir.str(p.name)
		dir.u16(ver)
		dir.u32(raw.Len())
		data.Write(raw.Bytes())
	}
	m.u16(ver)
	m.u32(m.Len() + 6 + dir.Len())
	m.u16(len(blocks) + 1)
	m.Write(dir.Bytes())
	m.Write(data.Bytes())
	raw := m.Bytes()
	binary.LittleEndian.PutUint16(raw[len(raw)-2:], crc16(raw[:len(raw)-2]))
	return raw
}
func TestSORUnitsAndPeaks(t *testing.T) {
	for _, v2 := range []bool{false, true} {
		r, e := ParseSOR(bytes.NewReader(fixture(v2, 16000)))
		if e != nil {
			t.Fatal(e)
		}
		if r.Checksum != "valid" || r.WavelengthNM != 1550 || r.PulseNS != 100 || r.Index != 1.5 || r.Operator != "test" || r.Instrument != "Meter Q6" || len(r.Events) != 2 || r.LengthM != 1998.616 || *r.TotalLossDB != 2.2 || *r.AverageDBKm != 1.101 || !r.Events[0].Warning || r.Events[1].Warning {
			t.Fatal(r.Summary())
		}
		if len(r.Points) > 1200 || r.Points[0].M != 0 || r.Points[len(r.Points)-1].M != rounded(15999*500000*cPerTick/10000/1.5) {
			t.Fatal("sample positions")
		}
		var top float64
		last := -1.0
		for _, p := range r.Points {
			if p.M <= last {
				t.Fatal("out of order")
			}
			last = p.M
			top = max(top, p.DB)
		}
		if top != 4.9 {
			t.Fatal(top)
		}
		if r.Summary().Points != nil {
			t.Fatal("summary contains samples")
		}
	}
}
func TestMalformed(t *testing.T) {
	b := fixture(true, 4)
	for n := range b {
		if _, e := ParseSOR(bytes.NewReader(b[:n])); e == nil {
			t.Fatalf("accepted truncation %d", n)
		}
	}
	for _, at := range []int{6, 10, 25, bytes.Index(b, []byte("DataPts\x00")) + 0} {
		v := bytes.Clone(b)
		v[at] = 255
		if _, e := ParseSOR(bytes.NewReader(v)); e == nil {
			t.Fatalf("accepted offset %d", at)
		}
	}
	if _, e := ParseSOR(io.LimitReader(zeros{}, MaxSORBytes+1)); e == nil || !strings.Contains(e.Error(), "16 MiB") {
		t.Fatal(e)
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }
func TestPowerGrades(t *testing.T) {
	for _, v := range []struct {
		rx    float64
		grade string
	}{{-2, "overload"}, {-9, "healthy"}, {-19, "marginal"}, {-21, "weak"}} {
		r, e := Calculate(PowerInput{SpecID: "1g-sm-10", RxDBm: v.rx})
		if e != nil || r.Grade != v.grade || r.LossDB != nil || r.ExpectedDB != nil {
			t.Fatal(r, e)
		}
	}
	tx, km := -3.1, 10.
	r, e := Calculate(PowerInput{SpecID: "1g-sm-10", RxDBm: -10, TxDBm: &tx, LengthKM: &km, Connectors: 2, Splices: 3})
	if e != nil || *r.LossDB != 6.9 || *r.ExpectedDB != 4.8 || *r.DeviationDB != 2.1 {
		t.Fatal(r, e)
	}
	for _, v := range []PowerInput{{SpecID: "?"}, {SpecID: "gpon", RxDBm: math.NaN()}, {SpecID: "epon", Splices: -1}} {
		if _, e := Calculate(v); e == nil {
			t.Fatal(v)
		}
	}
}

func TestChecksumMismatch(t *testing.T) {
	for _, v2 := range []bool{false, true} {
		b := fixture(v2, 64)
		b[len(b)-1] ^= 1
		r, e := ParseSOR(bytes.NewReader(b))
		if e != nil || r.Checksum != "mismatch" || len(r.Warnings) == 0 {
			t.Fatal(r, e)
		}
	}
}
