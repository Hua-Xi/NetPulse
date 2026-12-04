// SPDX-License-Identifier: GPL-3.0-only
package packetdiag

import (
	"strings"
	"testing"
	"time"
)

func TestRoutingHintsFromCapturedFrames(t *testing.T) {
	now := time.Unix(1, 0)
	a := New(nil, nil)
	frame := func(protocol byte, dst [4]byte, payload []byte) []byte {
		b := make([]byte, 34+len(payload))
		copy(b[:14], []byte{1, 0, 94, 0, 0, dst[3], 0, 1, 2, 3, 4, 5, 8, 0})
		b[14], b[22], b[23] = 0x45, 255, protocol
		be.PutUint16(b[16:], uint16(20+len(payload)))
		copy(b[26:], []byte{10, 18, 40, 5})
		copy(b[30:], dst[:])
		copy(b[34:], payload)
		return b
	}
	udp := func(payload []byte) []byte {
		p := make([]byte, 8+len(payload))
		be.PutUint16(p[2:], 1985)
		be.PutUint16(p[4:], uint16(len(p)))
		copy(p[8:], payload)
		return p
	}
	ospf := make([]byte, 44)
	copy(ospf, []byte{2, 1, 0, 44, 10, 1, 1, 1})
	copy(ospf[24:28], []byte{255, 255, 252, 0})
	v2 := make([]byte, 42)
	copy(v2, []byte{1, 40, 2, 0, 6, 4, 1, 2})
	be.PutUint32(v2[14:], 105)
	copy(v2[26:], []byte{10, 18, 40, 2})
	for _, row := range []struct {
		b           []byte
		proto, addr string
	}{
		{frame(112, [4]byte{224, 0, 0, 18}, []byte{0x31, 12, 98, 1, 0, 100, 0, 0, 10, 18, 40, 1}), "VRRP", "10.18.40.1"},
		{frame(17, [4]byte{224, 0, 0, 2}, udp([]byte{0, 0, 16, 3, 10, 90, 7, 0, 1, 2, 3, 4, 5, 6, 7, 8, 10, 18, 40, 3})), "HSRP", "10.18.40.3"},
		{frame(17, [4]byte{224, 0, 0, 102}, udp(v2)), "HSRP", "10.18.40.2"},
		{frame(89, [4]byte{224, 0, 0, 5}, ospf), "OSPF Hello", "10.18.40.0/22"},
	} {
		for i := range len(row.b) {
			if got := routing(decodeEthernet(row.b[:i])); len(got) != 0 {
				t.Fatalf("accepted truncated %s at %d", row.proto, i)
			}
		}
		a.Observe(row.b, now)
		a.Observe(row.b, now)
		got := routing(decodeEthernet(row.b))
		if len(got) != 1 || got[0].Protocol != row.proto || got[0].Network+got[0].VirtualIP != row.addr {
			t.Fatalf("%s: %+v", row.proto, got)
		}
	}
	r := a.Report(now)
	if len(r.Routing) != 4 || !strings.Contains(r.Brief, "10.18.40.0/22") || strings.Contains(r.Redacted, "10.18.40") {
		t.Fatalf("%+v", r)
	}
}
