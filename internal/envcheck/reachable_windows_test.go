package envcheck

import (
	"golang.org/x/sys/windows"
	"testing"
	"unsafe"
)

func TestNeighborFreshnessAndLayout(t *testing.T) {
	r := neighborRow{}
	if unsafe.Sizeof(r) != 88 || unsafe.Offsetof(r.State) != 76 || unsafe.Offsetof(neighborTable{}.First) != 8 {
		t.Fatal("invalid MIB_IPNET_ROW2 ABI")
	}
	r.Address.Family = windows.AF_INET
	r.MACLength = 6
	for state := uint32(0); state <= 6; state++ {
		r.State = state
		if currentNeighbor(r) != (state == 5) {
			t.Fatal(state)
		}
	}
	r.State = 5
	r.Flags = 2
	if currentNeighbor(r) {
		t.Fatal("unreachable flag")
	}
}
