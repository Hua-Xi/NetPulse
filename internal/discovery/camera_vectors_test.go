package discovery

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// ReplyHex supports redacted binary DHIP frames as well as the textual fixtures.
type cameraVector struct {
	Protocol, Firmware, Operation, Source, Reply, ReplyHex, WantIP string
	Reject                                                         bool
}

func TestCameraProtocolVectors(t *testing.T) {
	b, e := os.ReadFile("testdata/camera_vectors.json")
	if e != nil {
		t.Fatal(e)
	}
	var vectors []cameraVector
	if e = json.Unmarshal(b, &vectors); e != nil {
		t.Fatal(e)
	}
	for _, v := range vectors {
		a, e := CameraProtocol(v.Protocol)
		if e != nil {
			t.Fatal(e)
		}
		raw := []byte(v.Reply)
		if v.ReplyHex != "" {
			raw, e = hex.DecodeString(v.ReplyHex)
			if e != nil {
				t.Fatal(e)
			}
		}
		d, e := a.DecodeReply(v.Operation, v.Firmware, v.Source, raw)
		if v.Reject {
			if !errors.Is(e, ErrCameraHandshake) {
				t.Fatal(v, e)
			}
			continue
		}
		if e != nil || d.IP != v.WantIP {
			t.Fatal(v, d, e)
		}
	}
}
