// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWireWindowsPacketInfo(t *testing.T) {
	buf := make([]byte, wireHdr+wireInfo)
	binary.LittleEndian.PutUint32(buf, uint32(len(buf)))
	binary.LittleEndian.PutUint32(buf[wireWord+4:], windows.IP_PKTINFO)
	copy(buf[wireHdr:], []byte{192, 168, 1, 10})
	binary.LittleEndian.PutUint32(buf[wireHdr+4:], 300)
	if got := wireWindowsIndex(buf); got != 300 {
		t.Fatalf("unexpected interface %d", got)
	}
	other := make([]byte, wireHdr)
	binary.LittleEndian.PutUint32(other, uint32(len(other)))
	binary.LittleEndian.PutUint32(other[wireWord:], 41) // IPPROTO_IPV6
	if got := wireWindowsIndex(append(other, buf...)); got != 300 {
		t.Fatal("did not advance past unrelated control message")
	}
	for n := range buf {
		if got := wireWindowsIndex(buf[:n]); got != 0 {
			t.Fatalf("accepted truncated control message of %d bytes", n)
		}
	}
}
