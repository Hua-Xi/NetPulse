package cctvrtsp

import "encoding/binary"

// A timestamp alone can be an SPS, a single fragment, or the last slice of a
// picture that started before PLAY. Require a first slice, contiguous payloads,
// completed fragment chain, and an end-of-picture marker on the selected track.
type videoFrame struct {
	codec                      string
	started, valid, firstSlice bool
	ts, ssrc                   uint32
	last                       uint16
	fragment                   byte
	jpegOffset                 int
}

func (f *videoFrame) supported() bool {
	switch f.codec {
	case "H264", "H265", "HEVC", "JPEG":
		return true
	}
	return false
}

func (f *videoFrame) add(packet []byte, pt int) bool {
	body := videoPayload(packet, pt)
	if len(body) == 0 {
		return false
	}
	ts := binary.BigEndian.Uint32(packet[4:8])
	src := binary.BigEndian.Uint32(packet[8:12])
	seq := binary.BigEndian.Uint16(packet[2:4])
	if !f.started || ts != f.ts || src != f.ssrc {
		*f = videoFrame{codec: f.codec, started: true, valid: true, ts: ts, ssrc: src}
	} else if seq == f.last {
		return false
	} else if seq != f.last+1 {
		f.valid = false
	}
	f.last = seq
	if !f.valid {
		return false
	}
	switch f.codec {
	case "H264":
		f.valid = f.h264(body)
	case "H265", "HEVC":
		f.valid = f.h265(body)
	case "JPEG":
		f.valid = f.jpeg(body)
	default:
		f.valid = false
	}
	return f.valid && f.firstSlice && f.fragment == 0 && packet[1]&0x80 != 0
}

func (f *videoFrame) nal(body []byte, hevc bool) bool {
	if len(body) < 2 || body[0]&0x80 != 0 {
		return false
	}
	if hevc {
		if len(body) < 3 || body[1]&7 == 0 {
			return false
		}
		if body[0]>>1 < 32 && body[2]&0x80 != 0 {
			f.firstSlice = true
		}
	} else if kind := body[0] & 31; kind >= 1 && kind <= 5 && body[1]&0x80 != 0 {
		f.firstSlice = true
	}
	return true
}

func (f *videoFrame) aggregation(p []byte, hevc bool) bool {
	if len(p) == 0 || f.fragment != 0 {
		return false
	}
	for len(p) > 0 {
		if len(p) < 2 {
			return false
		}
		n := int(binary.BigEndian.Uint16(p))
		p = p[2:]
		if n < 1 || n > len(p) || !f.nal(p[:n], hevc) {
			return false
		}
		p = p[n:]
	}
	return true
}

func (f *videoFrame) fu(header, kind, first byte, vcl bool) bool {
	start, end := header&0x80 != 0, header&0x40 != 0
	if start && end {
		return false
	}
	if start {
		if f.fragment != 0 {
			return false
		}
		f.fragment = kind + 1
		if vcl && first&0x80 != 0 {
			f.firstSlice = true
		}
	} else if f.fragment != kind+1 {
		return false
	}
	if end {
		f.fragment = 0
	}
	return true
}

func (f *videoFrame) h264(p []byte) bool {
	if p[0]&0x80 != 0 {
		return false
	}
	switch kind := p[0] & 31; kind {
	case 24:
		return f.aggregation(p[1:], false)
	case 28:
		if len(p) < 3 || p[1]&0x20 != 0 {
			return false
		}
		k := p[1] & 31
		return k >= 1 && k <= 23 && f.fu(p[1], k, p[2], k <= 5)
	default:
		return kind >= 1 && kind <= 23 && f.fragment == 0 && f.nal(p, false)
	}
}
func (f *videoFrame) h265(p []byte) bool {
	if len(p) < 3 || p[0]&0x80 != 0 || p[1]&7 == 0 {
		return false
	}
	switch kind := (p[0] >> 1) & 63; kind {
	case 48:
		return f.aggregation(p[2:], true)
	case 49:
		if len(p) < 4 {
			return false
		}
		k := p[2] & 63
		return k < 48 && f.fu(p[2], k, p[3], k < 32)
	default:
		return kind < 48 && f.fragment == 0 && f.nal(p, true)
	}
}
func (f *videoFrame) jpeg(p []byte) bool {
	if len(p) < 9 {
		return false
	}
	offset := int(p[1])<<16 | int(p[2])<<8 | int(p[3])
	if offset != f.jpegOffset {
		return false
	}
	h := 8
	if p[4] >= 64 && p[4] <= 127 {
		h += 4
	}
	if offset == 0 && p[5] >= 128 {
		if len(p) < h+4 {
			return false
		}
		h += 4 + int(binary.BigEndian.Uint16(p[h+2:h+4]))
	}
	if len(p) <= h {
		return false
	}
	if offset == 0 {
		f.firstSlice = true
	}
	f.jpegOffset += len(p) - h
	return true
}
