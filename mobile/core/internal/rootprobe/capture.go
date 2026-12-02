package rootprobe

import (
	"encoding/binary"
	"time"
)

type capture struct {
	data []byte
	full bool
}

func little(dst []byte, values ...uint32) []byte {
	for _, v := range values {
		dst = binary.LittleEndian.AppendUint32(dst, v)
	}
	return dst
}

func newCapture() capture {
	return capture{data: little(nil,
		0x0A0D0D0A, 28, 0x1A2B3C4D, 1, ^uint32(0), ^uint32(0), 28,
		1, 20, 1, 65535, 20)}
}

func (c *capture) packet(frame []byte, length int, now time.Time) {
	padded := (len(frame) + 3) &^ 3
	size := 32 + padded
	if len(c.data)+size > 2<<20 {
		c.full = true
	}
	if c.full {
		return
	}
	stamp := uint64(now.UnixMicro())
	c.data = little(c.data, 6, uint32(size), 0, uint32(stamp>>32), uint32(stamp), uint32(len(frame)), uint32(length))
	c.data = append(c.data, frame...)
	c.data = append(c.data, make([]byte, padded-len(frame))...)
	c.data = little(c.data, uint32(size))
}
