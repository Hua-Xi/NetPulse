package capture

import (
	"encoding/binary"
	"io"
)

func WriteNG(w io.Writer, r Report) error {
	le := binary.LittleEndian
	block := func(kind uint32, words []uint32, p []byte) error {
		size := 12 + 4*len(words) + (len(p)+3)&^3
		buf := make([]byte, size)
		le.PutUint32(buf, kind)
		le.PutUint32(buf[4:], uint32(size))
		off := 8
		for _, v := range words {
			le.PutUint32(buf[off:], v)
			off += 4
		}
		copy(buf[off:], p)
		le.PutUint32(buf[size-4:], uint32(size))
		n, e := w.Write(buf)
		if e == nil && n != len(buf) {
			return io.ErrShortWrite
		}
		return e
	}
	if e := block(0x0a0d0d0a, []uint32{0x1a2b3c4d, 1, 0xffffffff, 0xffffffff}, nil); e != nil {
		return e
	}
	if e := block(1, []uint32{1, 65535}, nil); e != nil {
		return e
	}
	for _, p := range r.Packets {
		us := uint64(p.Time.UnixMicro())
		if e := block(6, []uint32{0, uint32(us >> 32), uint32(us), uint32(len(p.raw)), uint32(p.Wire)}, p.raw); e != nil {
			return e
		}
	}
	return nil
}
