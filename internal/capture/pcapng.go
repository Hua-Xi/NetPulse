package capture

import (
	"encoding/binary"
	"io"
)

func writeBlock(w io.Writer, kind uint32, words []uint32, p []byte) error {
	le := binary.LittleEndian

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

func Header(w io.Writer) error {
	if e := writeBlock(w, 0x0a0d0d0a, []uint32{0x1a2b3c4d, 1, 0xffffffff, 0xffffffff}, nil); e != nil {
		return e
	}
	return writeBlock(w, 1, []uint32{1, 65535}, nil)
}
func WritePacket(w io.Writer, p Packet) error {
	us := uint64(p.Time.UnixMicro())
	return writeBlock(w, 6, []uint32{0, uint32(us >> 32), uint32(us), uint32(len(p.raw)), uint32(p.Wire)}, p.raw)
}
func WriteNG(w io.Writer, r Report) error {
	if err := Header(w); err != nil {
		return err
	}
	for _, p := range r.Packets {
		if err := WritePacket(w, p); err != nil {
			return err
		}
	}
	return nil
}
