//go:build linux

package rootprobe

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestEthernetEvidenceAndPCAPNG(t *testing.T) {
	mac1 := net.HardwareAddr{2, 0, 0, 0, 0, 1}
	mac2 := net.HardwareAddr{2, 0, 0, 0, 0, 2}
	ip := netip.MustParseAddr("192.0.2.8")
	target := netip.MustParseAddr("192.0.2.9")
	frame := arpWhoHas(mac1, ip, target)
	other := arpWhoHas(mac2, ip, target)
	a := newAnalyzer(mac1, 0)
	now := time.Now()
	a.observe(frame, now)
	a.observe(other, now)
	r := a.finish(time.Second)
	if len(r.Neighbors) != 1 || r.Neighbors[0].MAC != mac2.String() || len(r.Alerts) != 1 {
		t.Fatalf("%+v", r)
	}
	c := newCapture()
	c.packet(frame, len(frame), now)
	want := []uint32{0x0A0D0D0A, 1, 6}
	data := c.data
	for _, typ := range want {
		if len(data) < 12 || binary.LittleEndian.Uint32(data) != typ {
			t.Fatal("missing PCAPNG block", typ)
		}
		size := int(binary.LittleEndian.Uint32(data[4:]))
		if size > len(data) || binary.LittleEndian.Uint32(data[size-4:]) != uint32(size) {
			t.Fatal("bad block", size)
		}
		data = data[size:]
	}
	if len(data) != 0 {
		t.Fatal("unexpected trailing bytes")
	}
}

func TestTFTPMultipleBlocksRoundTrip(t *testing.T) {
	// These functions only see datagrams; writing an exact multiple must entail a final empty block.
	contents := bytes.Repeat([]byte{0x35}, 1024)
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, err := net.DialUDP("udp4", nil, listener.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	_ = listener.SetDeadline(time.Now().Add(3 * time.Second))
	written := make(chan error, 1)
	go func() {
		_, err := tftpDownload(ctx, client, contents)
		written <- err
	}()
	var buf [517]byte
	var output []byte
	for block := uint16(1); block <= 3; block++ {
		n, addr, err := listener.ReadFromUDP(buf[:])
		if err != nil {
			t.Fatal(err)
		}
		if n < 4 || be.Uint16(buf[:]) != 3 || be.Uint16(buf[2:]) != block {
			t.Fatal("invalid DATA block")
		}
		ack := []byte{0, 4, 0, 0}
		be.PutUint16(ack[2:], block)
		if _, err = listener.WriteToUDP(ack, addr); err != nil {
			t.Fatal(err)
		}
		output = append(output, buf[4:n]...)
	}
	if err := <-written; err != nil || !bytes.Equal(output, contents) {
		t.Fatal(len(output), err)
	}
}
