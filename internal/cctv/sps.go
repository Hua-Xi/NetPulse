package cctv

import (
	"encoding/base64"
	"strings"
)

// Read only sequence parameter set fields preceding the display dimensions.
type bits struct {
	p   []byte
	pos int
	bad bool
}

func (b *bits) read(n int) int {
	if n < 0 || n > 32 || b.pos+n > len(b.p)*8 {
		b.bad = true
		return 0
	}
	v := 0
	for i := 0; i < n; i++ {
		v = v*2 + int(b.p[b.pos/8]>>(7-b.pos%8)&1)
		b.pos++
	}
	return v
}
func (b *bits) skip(n int) {
	if b.pos+n > len(b.p)*8 {
		b.bad = true
	}
	b.pos += n
}
func (b *bits) ue() int {
	zero := 0
	for !b.bad && b.read(1) == 0 {
		zero++
		if zero > 20 {
			b.bad = true
			return 0
		}
	}
	return (1 << zero) - 1 + b.read(zero)
}
func (b *bits) se() int {
	v := b.ue()
	if v%2 == 0 {
		return -v / 2
	}
	return (v + 1) / 2
}
func dimensions(t Track, fmtp string) (int, int) {
	for _, entry := range strings.Split(fmtp, ";") {
		k, val, _ := strings.Cut(strings.TrimSpace(entry), "=")
		skip := 0
		switch {
		case t.Codec == "H264" && k == "sprop-parameter-sets":
			skip = 1
		case t.Codec == "H265" && k == "sprop-sps":
			skip = 2
		default:
			continue
		}
		val, _, _ = strings.Cut(val, ",")
		if len(val) > 8192 {
			continue
		}
		nal, e := base64.StdEncoding.DecodeString(val)
		if e != nil || len(nal) <= skip || skip == 1 && nal[0]&31 != 7 || skip == 2 && (nal[0]>>1)&63 != 33 {
			continue
		}
		var rbsp []byte
		z := 0
		for _, v := range nal[skip:] {
			if z >= 2 && v == 3 {
				z = 0
				continue
			}
			rbsp = append(rbsp, v)
			if v == 0 {
				z++
			} else {
				z = 0
			}
		}
		b := bits{p: rbsp}
		var w, h int
		if skip == 1 {
			w, h = h264Size(&b)
		} else {
			w, h = hevcSize(&b)
		}
		if !b.bad && w > 0 && h > 0 && w <= 65535 && h <= 65535 {
			return w, h
		}
	}
	return 0, 0
}
func chromaUnits(ch int) (int, int) {
	switch ch {
	case 1:
		return 2, 2
	case 2:
		return 2, 1
	default:
		return 1, 1
	}
}
func h264Size(b *bits) (int, int) {
	profile := b.read(8)
	b.skip(16)
	b.ue()
	ch := 1
	switch profile {
	case 100, 110, 122, 244, 44, 83, 86, 118, 128, 138, 139, 134, 135, 144:
		ch = b.ue()
		if ch > 3 {
			b.bad = true
			return 0, 0
		}
		separate := ch == 3 && b.read(1) == 1
		b.ue()
		b.ue()
		b.skip(1)
		if b.read(1) != 0 {
			count := 8
			if ch == 3 {
				count = 12
			}
			for i := 0; i < count; i++ {
				if b.read(1) == 0 {
					continue
				}
				last, next := 8, 8
				size := 16
				if i >= 6 {
					size = 64
				}
				for j := 0; j < size; j++ {
					if next != 0 {
						next = (last + b.se() + 256) & 255
					}
					if next != 0 {
						last = next
					}
				}
			}
		}
		if separate {
			ch = 0
		}
	}
	b.ue()
	switch b.ue() {
	case 0:
		b.ue()
	case 1:
		b.skip(1)
		b.se()
		b.se()
		n := b.ue()
		if n > 255 {
			b.bad = true
			return 0, 0
		}
		for i := 0; i < n; i++ {
			b.se()
		}
	}
	b.ue()
	b.skip(1)
	w := (b.ue() + 1) * 16
	h := (b.ue() + 1) * 16
	rows := 2 - b.read(1)
	if rows == 2 {
		b.skip(1)
	}
	b.skip(1)
	h *= rows
	if b.read(1) == 1 {
		x, y := chromaUnits(ch)
		w -= (b.ue() + b.ue()) * x
		h -= (b.ue() + b.ue()) * y * rows
	}
	return w, h
}
func hevcSize(b *bits) (int, int) {
	b.skip(4)
	layers := b.read(3)
	b.skip(1 + 96)
	var prof, lev [8]int
	for i := 0; i < layers; i++ {
		prof[i] = b.read(1)
		lev[i] = b.read(1)
	}
	if layers > 0 {
		b.skip(2 * (8 - layers))
	}
	for i := 0; i < layers; i++ {
		if prof[i] != 0 {
			b.skip(88)
		}
		if lev[i] != 0 {
			b.skip(8)
		}
	}
	b.ue()
	ch := b.ue()
	if ch > 3 {
		b.bad = true
		return 0, 0
	}
	if ch == 3 && b.read(1) == 1 {
		ch = 0
	}
	w, h := b.ue(), b.ue()
	if b.read(1) == 1 {
		x, y := chromaUnits(ch)
		w -= (b.ue() + b.ue()) * x
		h -= (b.ue() + b.ue()) * y
	}
	return w, h
}
