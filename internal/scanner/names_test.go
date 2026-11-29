package scanner

import (
	"encoding/binary"
	"testing"
)

func TestNBStatusBounds(t *testing.T) {
	b := make([]byte, 12)
	binary.BigEndian.PutUint16(b, 214)
	b[2] = 128
	b[7] = 1
	b = append(b, 0, 0, 33, 0, 1, 0, 0, 0, 0, 0, 19, 1)
	b = append(b, []byte("OFFICE-NAS     ")...)
	b = append(b, 0, 0, 0)
	if n := parseStatus(b, 214); n != "OFFICE-NAS" {
		t.Fatal(n)
	}
	for i := 0; i < len(b); i++ {
		if parseStatus(b[:i], 214) != "" {
			t.Fatal("truncated", i)
		}
	}
	if parseStatus(b, 12) != "" {
		t.Fatal("foreign answer")
	}
}
