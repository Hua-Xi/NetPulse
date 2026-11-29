//go:build windows

package envcheck

import (
	"context"
	"encoding/binary"
	"testing"
)

func TestParseARPBoundsAndRows(t *testing.T) {
	data := make([]byte, 28)
	binary.LittleEndian.PutUint32(data[:4], 1)
	binary.LittleEndian.PutUint32(data[8:12], 6)
	copy(data[12:18], []byte{0, 1, 2, 3, 4, 5})
	copy(data[20:24], []byte{192, 168, 1, 1})
	binary.LittleEndian.PutUint32(data[24:28], 3)
	rows, err := parseARP(data)
	if err != nil || rows["192.168.1.1"] != "00:01:02:03:04:05" {
		t.Fatal(rows, err)
	}
	if _, err = parseARP(data[:27]); err == nil {
		t.Fatal("accepted short row")
	}
	if _, err = parseARP(data[:3]); err == nil {
		t.Fatal("accepted short header")
	}
}

func TestARPForSelectedInterfaceWithOverlappingIPs(t *testing.T) {
	data := make([]byte, 4+2*24)
	binary.LittleEndian.PutUint32(data, 2)
	for i, adapter := range []uint32{7, 12} {
		row := data[4+i*24:]
		binary.LittleEndian.PutUint32(row, adapter)
		binary.LittleEndian.PutUint32(row[4:], 6)
		copy(row[8:], []byte{2, 0, 0, 0, 0, byte(adapter)})
		copy(row[16:], []byte{192, 168, 1, 1})
		binary.LittleEndian.PutUint32(row[20:], 3)
	}
	rows, err := parseARPForInterface(data, 7)
	if err != nil || len(rows) != 1 || rows["192.168.1.1"] != "02:00:00:00:00:07" {
		t.Fatal(rows, err)
	}
}

func TestARPCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ARP(ctx); err == nil {
		t.Fatal("ignored cancellation")
	}
}
