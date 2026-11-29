//go:build windows

package switchcli

import (
	"testing"
	"unsafe"
)

func TestCOMABI(t *testing.T) {
	var d dcb
	if unsafe.Sizeof(d) != 28 || unsafe.Offsetof(d.Flags) != 8 || unsafe.Offsetof(d.ByteSize) != 18 || unsafe.Offsetof(d.Reserved1) != 26 || unsafe.Sizeof(commTimeouts{}) != 20 {
		t.Fatal("Windows DCB/COMMTIMEOUTS layout")
	}
}
