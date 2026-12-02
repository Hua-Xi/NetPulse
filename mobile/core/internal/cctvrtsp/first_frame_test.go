package cctvrtsp

import (
	"context"
	"net"
	"testing"
	"time"
)

func vpacket(seq uint16, ts uint32, marker bool, bytes ...byte) []byte {
	b := packet(seq, ts)[:12]
	if marker {
		b[1] |= 0x80
	}
	return append(b, bytes...)
}

func TestPowerFrameNeedsPictureNotSignallingOrPartialFragment(t *testing.T) {
	f := videoFrame{codec: "H264"}
	for _, p := range [][]byte{
		vpacket(1, 1, true, 0x67, 0x42, 0x00), // parameter set
		vpacket(2, 2, true, 0x7c, 0x45, 0x11), // end of a fragment that started before PLAY
		vpacket(3, 3, false, 0x7c, 0x85, 0xb8, 0x40),
		vpacket(5, 3, true, 0x7c, 0x45, 0x20), // missing packet 4
		vpacket(6, 4, true, 0x61, 0x20, 0x08), // not the first slice
	} {
		if f.add(p, 96) {
			t.Fatalf("accepted non-frame %x", p)
		}
	}
	if f.add(vpacket(7, 5, false, 0x7c, 0x85, 0xb8, 0x40), 96) || !f.add(vpacket(8, 5, true, 0x7c, 0x45, 0x20, 0x80), 96) {
		t.Fatal("intact H264 picture not found")
	}
	g := videoFrame{codec: "HEVC"}
	if !g.add(vpacket(1, 0, true, 0x26, 0x01, 0x80, 0x10), 96) {
		t.Fatal("intact H265 picture not found")
	}
	j := videoFrame{codec: "JPEG"}
	if !j.add(vpacket(1, 0, true, 0, 0, 0, 0, 0, 70, 20, 20, 0x94, 0x23), 96) {
		t.Fatal("intact JPEG RTP picture not found")
	}
}

func TestPowerRTSPWaitsForMarkedVideoAccessUnit(t *testing.T) {
	address := mock(t, func(c *camera, uri string) error {
		h, e := c.read("DESCRIBE", uri)
		if e != nil {
			return e
		}
		sdp := "v=0\r\nm=audio 0 RTP/AVP 8\r\na=control:audio\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=control:video\r\n"
		if e = c.reply(h, "200 OK", "Content-Base: "+uri+"/\r\n", sdp); e != nil {
			return e
		}
		h, e = c.read("SETUP", uri+"/video")
		if e != nil {
			return e
		}
		if e = c.reply(h, "200 OK", "Session: s\r\nTransport: RTP/AVP/TCP;unicast;interleaved=6-7\r\n", ""); e != nil {
			return e
		}
		h, e = c.read("PLAY", uri)
		if e != nil {
			return e
		}
		if e = c.reply(h, "200 OK", "", ""); e != nil {
			return e
		}
		wrongTrack := vpacket(1, 0, true, 0x65, 0xb8, 0x40)
		if e = c.frame(4, wrongTrack); e != nil {
			return e
		}
		wrongTrack[1] = 8 | 128
		if e = c.frame(6, wrongTrack); e != nil {
			return e
		}
		if e = c.frame(6, vpacket(1, 1, true, 0x67, 0x42, 0)); e != nil {
			return e
		}
		if e = c.frame(6, vpacket(2, 2, true, 0x65, 0xb8, 0x40)); e != nil {
			return e
		}
		_, e = c.read("TEARDOWN", uri)
		return e
	})
	var at time.Time
	_, e := probeOnLink(context.Background(), Request{URL: address, Username: "viewer", Password: "fixture", Seconds: 1}, true, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)}, &at)
	if e != nil || at.IsZero() {
		t.Fatalf("missing timestamp %v %v", at, e)
	}
}
