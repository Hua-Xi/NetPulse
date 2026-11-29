package cctvwall

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
)

type assembler struct {
	codec                 string
	buf, sps, pps         []byte
	seq                   uint16
	ts                    uint32
	elapsed               uint64
	seen, broken, fu, idr bool
	dropped               uint64
	jpegHeader            []byte
	quant                 [127][]byte
}

var startCode = []byte{0, 0, 0, 1}

func (a *assembler) param(b []byte) {
	if len(b) > 0 {
		switch b[0] & 31 {
		case 7:
			a.sps = append([]byte(nil), b...)
		case 8:
			a.pps = append([]byte(nil), b...)
		}
	}
}
func (a *assembler) nal(b []byte) {
	if len(b) == 0 {
		return
	}
	a.param(b)
	a.idr = a.idr || b[0]&31 == 5
	a.buf = append(a.buf, startCode...)
	a.buf = append(a.buf, b...)
}
func (a *assembler) packet(p []byte) (frame, bool) {
	var f frame
	if len(p) < 12 || p[0]>>6 != 2 {
		return f, false
	}
	off := 12 + 4*int(p[0]&15)
	if off > len(p) {
		return f, false
	}
	if p[0]&16 != 0 {
		if off+4 > len(p) {
			return f, false
		}
		off += 4 + 4*int(binary.BigEndian.Uint16(p[off+2:]))
	}
	end := len(p)
	if p[0]&32 != 0 {
		end -= int(p[end-1])
	}
	if off >= end {
		return f, false
	}
	seq := binary.BigEndian.Uint16(p[2:])
	ts := binary.BigEndian.Uint32(p[4:])
	mark := p[1]&128 != 0
	if a.seen && ts != a.ts {
		if len(a.buf) > 0 {
			a.dropped++
		}
		a.buf = nil
		a.broken = false
		a.fu = false
		a.idr = false
		a.elapsed += uint64(uint32(ts - a.ts))
	}
	if a.seen && seq != a.seq+1 {
		a.broken = true
	}
	a.seq = seq
	a.ts = ts
	a.seen = true
	b := p[off:end]
	if len(a.buf)+len(b) > 4<<20 {
		a.broken = true
	}
	if !a.broken {
		if a.codec == "JPEG" {
			a.jpegPayload(b)
		} else {
			switch k := b[0] & 31; {
			case k > 0 && k < 24:
				a.nal(b)
			case k == 24:
				for b = b[1:]; len(b) > 0; {
					if len(b) < 2 {
						a.broken = true
						break
					}
					n := int(binary.BigEndian.Uint16(b))
					b = b[2:]
					if n < 1 || n > len(b) {
						a.broken = true
						break
					}
					a.nal(b[:n])
					b = b[n:]
				}
			case k == 28 && len(b) > 2:
				if b[1]&128 != 0 {
					a.fu = true
					a.nal([]byte{b[0]&224 | b[1]&31})
				}
				if !a.fu {
					a.broken = true
					break
				}
				a.buf = append(a.buf, b[2:]...)
				if b[1]&64 != 0 {
					a.fu = false
				}
			default:
				a.broken = true
			}
		}
	}
	if !mark {
		return f, false
	}
	if a.broken || a.fu || len(a.buf) == 0 {
		a.dropped++
		a.buf = nil
		return f, false
	}
	f = frame{Timestamp: int64(a.elapsed/90) * 1000, Data: a.buf, Key: a.idr, Dropped: a.dropped}
	a.buf = nil
	if a.codec == "JPEG" {
		f.Codec = "jpeg"
		f.Key = true
		f.Data = append(append(append([]byte(nil), a.jpegHeader...), f.Data...), 0xff, 0xd9)
	} else {
		if len(a.sps) < 4 {
			return frame{}, false
		}
		f.Codec = fmt.Sprintf("avc1.%02X%02X%02X", a.sps[1], a.sps[2], a.sps[3])
		if f.Key {
			v := append(append([]byte(nil), startCode...), a.sps...)
			v = append(v, startCode...)
			v = append(v, a.pps...)
			f.Data = append(v, f.Data...)
		}
	}
	return f, true
}

// RFC 2435 baseline JPEG uses the standard Huffman tables. Reuse Go's baseline header.
func (a *assembler) jpegPayload(b []byte) {
	if len(b) < 8 {
		a.broken = true
		return
	}
	pos := int(b[1])<<16 | int(b[2])<<8 | int(b[3])
	typ, q := b[4], b[5]
	w, h := int(b[6])*8, int(b[7])*8
	if w == 0 {
		w = 2048
	}
	if h == 0 {
		h = 2048
	}
	b = b[8:]
	if pos != len(a.buf) || typ > 1 {
		a.broken = true
		return
	}
	if pos == 0 {
		var tables []byte
		if q >= 128 {
			if len(b) < 4 || b[1] != 0 {
				a.broken = true
				return
			}
			n := int(binary.BigEndian.Uint16(b[2:]))
			b = b[4:]
			if n == 0 && q != 255 && len(a.quant[q-128]) != 0 {
				tables = a.quant[q-128]
			} else if (n != 64 && n != 128) || len(b) < n {
				a.broken = true
				return
			}
			if n > 0 {
				tables = b[:n]
				if q != 255 {
					a.quant[q-128] = append(a.quant[q-128][:0], tables...)
				}
			}
			b = b[n:]
		} else if q == 0 || q > 99 {
			a.broken = true
			return
		}
		var sample bytes.Buffer
		jpeg.Encode(&sample, image.NewRGBA(image.Rect(0, 0, 8, 8)), &jpeg.Options{Quality: min(int(q), 99)})
		src := sample.Bytes()
		for i := 2; i+4 < len(src); {
			tag := src[i+1]
			sz := int(binary.BigEndian.Uint16(src[i+2:]))
			next := i + 2 + sz
			if sz < 2 || next > len(src) {
				a.broken = true
				return
			}
			switch tag {
			case 0xdb:
				if len(tables) > 0 {
					for k := i + 4; k+65 <= next; k += 65 {
						slot := int(src[k])
						if len(tables) == 64 {
							slot = 0
						}
						if slot > 1 {
							a.broken = true
							return
						}
						copy(src[k+1:k+65], tables[slot*64:(slot+1)*64])
					}
				}
			case 0xc0:
				binary.BigEndian.PutUint16(src[i+5:], uint16(h))
				binary.BigEndian.PutUint16(src[i+7:], uint16(w))
				if typ == 0 {
					src[i+11] = 0x21
				}
			case 0xda:
				a.jpegHeader = append(a.jpegHeader[:0], src[:next]...)
			}
			if tag == 0xda {
				break
			}
			i = next
		}
	}
	a.buf = append(a.buf, b...)
}
