package fiber

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Limit the input before decoding any block sizes or allocating curve points.
const MaxSORBytes = 16 << 20
const maxPoints = 1200
const cPerTick = 0.0299792458 // metres per 100 ps of one-way propagation in vacuum
var invalid = errors.New("SOR 数据不完整或字段长度不对，请从仪表重新导出")

type Point struct {
	M  float64 `json:"m"`
	DB float64 `json:"db"`
}
type Event struct {
	Number       int     `json:"number"`
	M            float64 `json:"m"`
	Kind         string  `json:"kind"`
	Code         string  `json:"code"`
	LossDB       float64 `json:"lossDB"`
	ReflectionDB float64 `json:"reflectionDB"`
	Warning      bool    `json:"warning"`
}
type Trace struct {
	Version      string   `json:"version"`
	Checksum     string   `json:"checksum"`
	WavelengthNM float64  `json:"wavelengthNM"`
	PulseNS      int      `json:"pulseNS"`
	Index        float64  `json:"index"`
	LengthM      float64  `json:"lengthM"`
	LengthKnown  bool     `json:"lengthKnown"`
	TotalLossDB  *float64 `json:"totalLossDB,omitempty"`
	AverageDBKm  *float64 `json:"averageDBKm,omitempty"`
	Instrument   string   `json:"instrument"`
	Operator     string   `json:"operator"`
	Cable        string   `json:"cable"`
	Events       []Event  `json:"events"`
	Points       []Point  `json:"points,omitempty"`
	Warnings     []string `json:"warnings"`
}

// Summary omits plotted samples and operator-entered identifiers for text-only analysis.
func (t Trace) Summary() Trace { t.Points = nil; t.Operator = ""; t.Cable = ""; return t }

type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if n < 0 || len(r.b) < n || r.err != nil {
		r.err = invalid
		return nil
	}
	d := r.b[:n]
	r.b = r.b[n:]
	return d
}
func (r *reader) u16() uint16 {
	d := r.take(2)
	if d == nil {
		return 0
	}
	return binary.LittleEndian.Uint16(d)
}
func (r *reader) u32() uint32 {
	d := r.take(4)
	if d == nil {
		return 0
	}
	return binary.LittleEndian.Uint32(d)
}
func (r *reader) str() string {
	n := bytes.IndexByte(r.b, 0)
	if n < 0 || n > 65535 {
		r.err = invalid
		return ""
	}
	d := r.take(n + 1)
	if d == nil {
		return ""
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(d[:n]), "�"))
}

func ParseSOR(src io.Reader) (Trace, error) {
	if src == nil {
		return Trace{}, invalid
	}
	data, e := io.ReadAll(io.LimitReader(src, MaxSORBytes+1))
	if e != nil {
		return Trace{}, errors.New("读取 SOR 文件失败")
	}
	if len(data) > MaxSORBytes {
		return Trace{}, errors.New("SOR 文件超过 16 MiB，请导出较短的测量记录")
	}
	r := reader{b: data}
	v2 := bytes.HasPrefix(data, []byte("Map\x00"))
	if v2 {
		r.take(4)
	}
	ver := r.u16()
	if (v2 && ver/100 != 2) || (!v2 && ver/100 != 1) {
		return Trace{}, errors.New("文件头不对，请选择 SR-4731 v1 或 v2 的 SOR 文件")
	}
	mapSize := int64(r.u32())
	count := int(r.u16()) - 1
	if mapSize > int64(len(data)) || mapSize < int64(len(data)-len(r.b)) || count < 1 || count > 4096 {
		return Trace{}, invalid
	}
	r.b = data[len(data)-len(r.b) : mapSize]
	blocks := map[string][]byte{}
	pos := mapSize
	for i := 0; i < count; i++ {
		name := r.str()
		r.u16()
		size := int64(r.u32())
		if r.err != nil || len(name) == 0 || size == 0 || pos+size > int64(len(data)) {
			return Trace{}, invalid
		}
		for _, c := range name {
			if c < 32 || c > 126 {
				return Trace{}, invalid
			}
		}
		if _, dup := blocks[name]; dup {
			return Trace{}, invalid
		}
		raw := data[pos : pos+size]
		pos += size
		if v2 && (name == "DataPts" || name == "GenParams" || name == "SupParams" || name == "KeyEvents" || name == "FxdParams" || name == "Cksum") {
			hdr := []byte(name + "\x00")
			if !bytes.HasPrefix(raw, hdr) {
				return Trace{}, invalid
			}
			raw = raw[len(hdr):]
		}
		blocks[name] = raw
	}
	if r.err != nil || len(r.b) != 0 || pos != int64(len(data)) {
		return Trace{}, invalid
	}
	t := Trace{Version: fmt.Sprintf("%d.%02d", ver/100, ver%100), Events: []Event{}, Warnings: []string{}}
	if b, ok := blocks["GenParams"]; ok {
		q := reader{b: b}
		q.take(2)
		t.Cable = q.str()
		q.str()
		if v2 {
			q.u16()
		}
		t.WavelengthNM = float64(q.u16())
		q.str()
		q.str()
		q.str()
		q.take(6)
		if v2 {
			q.take(4)
		}
		t.Operator = q.str()
		q.str()
		if q.err != nil {
			return Trace{}, invalid
		}
	}
	if b, ok := blocks["SupParams"]; ok {
		q := reader{b: b}
		supplier := q.str()
		model := q.str()
		t.Instrument = strings.TrimSpace(supplier + " " + model)
		for i := 0; i < 5; i++ {
			q.str()
		}
		if q.err != nil {
			return Trace{}, invalid
		}
	}
	f := reader{b: blocks["FxdParams"]}
	f.take(6)
	rawWave := float64(f.u16())
	f.take(4)
	if v2 {
		f.take(4)
	}
	n := int(f.u16())
	if n < 1 || n > 64 {
		return Trace{}, invalid
	}
	if n != 1 {
		return Trace{}, errors.New("这份记录含多组脉宽，请在仪表上按单条曲线导出后再导入")
	}
	t.PulseNS = int(f.u16())
	spacing := float64(f.u32())
	samples := int64(f.u32())
	t.Index = float64(f.u32()) / 1e5
	if v2 {
		f.take(26)
	} else {
		f.take(20)
	}
	threshold := float64(f.u16()) / 1000
	reflectLimit := -float64(f.u16()) / 1000
	f.take(2)
	if v2 {
		f.take(18)
	}
	if f.err != nil || !valid(t.Index, 1, 3) || spacing == 0 || samples < 1 || t.PulseNS == 0 {
		return Trace{}, invalid
	}
	if t.WavelengthNM != rawWave || rawWave < 400 {
		t.WavelengthNM = rawWave / 10
	}
	if t.WavelengthNM <= 0 {
		return Trace{}, invalid
	}
	dx := spacing * cPerTick / 1e4 / t.Index
	if b, ok := blocks["DataPts"]; ok {
		if e := readPoints(&t, b, dx, samples); e != nil {
			return Trace{}, e
		}
	} else {
		t.Warnings = append(t.Warnings, "文件只保存了事件，没有采样曲线。")
	}
	if b, ok := blocks["KeyEvents"]; ok {
		if e := readEvents(&t, b, v2, threshold, reflectLimit); e != nil {
			return Trace{}, e
		}
	} else {
		t.Warnings = append(t.Warnings, "仪表未保存事件表和链路损耗。")
	}
	if len(t.Points) == 0 && len(t.Events) == 0 {
		return Trace{}, errors.New("文件没有可显示的曲线或事件")
	}
	t.Checksum = "absent"
	if c, ok := blocks["Cksum"]; ok {
		if len(c) != 2 {
			return Trace{}, invalid
		}
		t.Checksum = "valid"
		if &c[0] != &data[len(data)-2] || crc16(data[:len(data)-2]) != binary.LittleEndian.Uint16(c) {
			t.Checksum = "mismatch"
			t.Warnings = append(t.Warnings, "文件校验值不符，出验收单前请核对原始记录。")
		}
	}
	if t.Checksum == "absent" {
		t.Warnings = append(t.Warnings, "原文件未提供 CRC-16 校验块。")
	}
	return t, nil
}

func readEvents(t *Trace, b []byte, v2 bool, threshold, reflectLimit float64) error {
	r := reader{b: b}
	n := int(r.u16())
	if n > len(r.b)/23 {
		return invalid
	}
	metres := cPerTick / t.Index
	for i := 0; i < n; i++ {
		ev := Event{Number: int(r.u16()), M: rounded(float64(r.u32()) * metres)}
		r.take(2)
		ev.LossDB = float64(int16(r.u16())) / 1000
		ev.ReflectionDB = float64(int32(r.u32())) / 1000
		ev.Code = string(r.take(8))
		if v2 {
			r.take(20)
		}
		comment := strings.ToLower(r.str())
		if r.err != nil {
			return invalid
		}
		switch {
		case ev.Code[1] == 'E':
			ev.Kind = "光纤末端（意外提前结束时排查断纤）"
			t.LengthM = ev.M
			t.LengthKnown = true
		case strings.Contains(comment, "bend") || strings.Contains(comment, "微弯"):
			ev.Kind = "弯曲损耗（仪表标注）"
		case ev.Code[0] == '0':
			ev.Kind = "非反射损耗（熔接点或弯曲）"
		case ev.Code[0] == '1':
			ev.Kind = "反射点（常见于连接器）"
		case ev.Code[0] == '2':
			ev.Kind = "复合事件"
		default:
			ev.Kind = "仪表事件"
		}
		ev.Warning = ev.Code[1] != 'E' && ((threshold > 0 && ev.LossDB > threshold) || (reflectLimit < 0 && ev.ReflectionDB < 0 && ev.ReflectionDB > reflectLimit))
		t.Events = append(t.Events, ev)
	}
	loss := float64(int32(r.u32())) / 1000
	start := int64(int32(r.u32()))
	finish := int64(r.u32())
	r.take(10)
	if r.err != nil {
		return invalid
	}
	t.TotalLossDB = ptr(loss)
	if finish > start {
		span := float64(finish-start) * metres
		t.AverageDBKm = ptr(loss * 1000 / span)
	}
	if !t.LengthKnown {
		t.Warnings = append(t.Warnings, "没有明确末端事件，无法确认实际纤长。")
	}
	return nil
}

func readPoints(t *Trace, b []byte, dx float64, expected int64) error {
	r := reader{b: b}
	n := int64(r.u32())
	groups := int(r.u16())
	if n < 1 || n > int64(len(r.b))/2 || groups < 1 {
		return invalid
	}
	if n != expected {
		t.Warnings = append(t.Warnings, "曲线点数与仪表设置不同，按实际记录绘图。")
	}
	// Keep the first and last samples, and both extrema from each interior bucket.
	const buckets = (maxPoints - 2) / 2
	var bucket int64 = -1
	var lo, hi Point
	flush := func() {
		if bucket < 0 {
			return
		}
		if hi.M < lo.M {
			t.Points = append(t.Points, hi, lo)
		} else if hi.M > lo.M {
			t.Points = append(t.Points, lo, hi)
		} else {
			t.Points = append(t.Points, lo)
		}
	}
	var index int64
	var minimum float64
	for g := 0; g < groups; g++ {
		count := int64(r.u32())
		scale := float64(r.u16()) / 1e6
		if count < 1 || count > n-index || count > int64(len(r.b))/2 || scale == 0 {
			return invalid
		}
		for j := int64(0); j < count; j++ {
			p := Point{M: float64(index) * dx, DB: -float64(r.u16()) * scale}
			minimum = min(minimum, p.DB)
			if n <= maxPoints || index == 0 {
				t.Points = append(t.Points, p)
			} else if index == n-1 {
				flush()
				t.Points = append(t.Points, p)
			} else {
				slot := (index - 1) * buckets / (n - 2)
				if slot != bucket {
					flush()
					bucket = slot
					lo = p
					hi = p
				} else {
					if p.DB < lo.DB {
						lo = p
					}
					if p.DB > hi.DB {
						hi = p
					}
				}
			}
			index++
		}
	}
	if r.err != nil || index != n || len(r.b) != 0 {
		return invalid
	}
	for i := range t.Points {
		p := &t.Points[i]
		p.M = rounded(p.M)
		p.DB = rounded(p.DB - minimum)
	}
	return nil
}
func crc16(b []byte) uint16 {
	// CRC-16/CCITT-FALSE, over the file up to the two checksum bytes.
	var table [256]uint16
	for i := range table {
		v := uint16(i) << 8
		for k := 0; k < 8; k++ {
			if v&0x8000 != 0 {
				v = v<<1 ^ 0x1021
			} else {
				v <<= 1
			}
		}
		table[i] = v
	}
	crc := uint16(0xffff)
	for _, v := range b {
		crc = crc<<8 ^ table[byte(crc>>8)^v]
	}
	return crc
}
