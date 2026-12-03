package cctvwall

import (
	"context"
	"encoding/hex"
	"errors"
	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/base"
	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/pion/rtp"
	"net"
	"netpulse.mobile/internal/cctv"
	"testing"
	"time"
)

type cameraFixture struct{ stream *gortsplib.ServerStream }

func (f *cameraFixture) OnDescribe(*gortsplib.ServerHandlerOnDescribeCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return &base.Response{StatusCode: base.StatusOK}, f.stream, nil
}
func (f *cameraFixture) OnSetup(*gortsplib.ServerHandlerOnSetupCtx) (*base.Response, *gortsplib.ServerStream, error) {
	return &base.Response{StatusCode: base.StatusOK}, f.stream, nil
}
func (f *cameraFixture) OnPlay(*gortsplib.ServerHandlerOnPlayCtx) (*base.Response, error) {
	return &base.Response{StatusCode: base.StatusOK}, nil
}
func TestRTSPReceiver(t *testing.T) {
	decode := func(s string) []byte {
		v, e := hex.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	// Tiny synthetic 160x96 black image, H.264 constrained baseline.
	media := &description.Media{Type: description.MediaTypeVideo, Formats: []format.Format{&format.H264{PayloadTyp: 96, SPS: decode("6742c00ad9028db0110000030001000003000a8f122648"), PPS: decode("68cb83cb20"), PacketizationMode: 1}}}
	frame := []byte{0x65, 0x88, 0x84, 0x04, 0xbc, 0x98, 0xa0, 0x00, 0x38, 0xa3, 0x27, 0x27, 0x27, 0x27, 0x27, 0x27, 0x27, 0x27, 0x27, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x75, 0xd7, 0x5d, 0x78}
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	fixture := &cameraFixture{}
	server := gortsplib.Server{RTSPAddress: ln.Addr().String(), Listen: func(string, string) (net.Listener, error) { return ln, nil }, Handler: fixture}
	if e = server.Start(); e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	fixture.stream = gortsplib.NewServerStream(&server, &description.Session{Medias: []*description.Media{media}})
	defer fixture.stream.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	raw := "rtsp://" + ln.Addr().String() + "/sub"
	if e = pull(ctx, cctv.Device{}, raw, false, func(packet) {}); !errors.Is(e, errFormat) {
		t.Fatalf("legacy client must fall back to HTTP JPEG: %v", e)
	}
	got := make(chan packet, 1)
	exit := make(chan error, 1)
	go func() {
		exit <- pull(ctx, cctv.Device{}, raw, true, func(p packet) {
			select {
			case got <- p:
			default:
			}
		})
	}()
	tick := time.NewTicker(30 * time.Millisecond)
	defer tick.Stop()
	for seq := uint16(1); ; seq++ {
		select {
		case p := <-got:
			cancel()
			if p.w != 160 || p.h != 96 || p.mode != "fMP4" || len(p.data) == 0 {
				t.Fatal("missing stream dimensions")
			}
			select {
			case <-exit:
				return
			case <-time.After(2 * time.Second):
				t.Fatal("RTSP connection did not close")
			}
		case <-ctx.Done():
			t.Fatal("camera timed out")
		case e := <-exit:
			t.Fatalf("receiver exited early: %v", e)
		case <-tick.C:
			fixture.stream.WritePacketRTP(media, &rtp.Packet{Header: rtp.Header{Version: 2, Marker: true, PayloadType: 96, SequenceNumber: seq, Timestamp: uint32(seq) * 18000, SSRC: 4221}, Payload: frame})
		}
	}
}
