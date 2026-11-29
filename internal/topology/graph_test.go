package topology

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"math"
	"testing"
)

func TestAnchorsAndMount(t *testing.T) {
	var g Graph
	g.Observe("NIC A", "10.0.0.1", "00:01:02:03:04:05", "10.0.0.8", "00:10:20:30:40:50", "camera", "SADP", false)
	g.Observe("NIC B", "10.0.0.1", "00:01:02:03:04:05", "192.168.2.3", "", "unknown", "SSDP", true)
	g.Guide()
	if len(g.Hints) < 1 || len(g.Nodes) != 5 {
		t.Fatal(g)
	}
	a := "ip/10.0.0.8"
	root := "ip/10.0.0.1"
	if e := g.Mount(a, root); e != nil {
		t.Fatal(e)
	}
	if g.Mount(root, a) == nil || g.Mount(a, a) == nil || g.Mount(a, "none") == nil {
		t.Fatal("bad parent")
	}
	g.Observe("NIC B", "10.0.0.1", "00:01:02:03:04:05", "10.0.0.9", "00:10:20:30:40:50", "", "ARP", false)
	if v := g.Nodes[a]; v.Parent != root || !v.Manual || v.IP != "10.0.0.8" || g.Nodes["ip/10.0.0.9"].IP != "10.0.0.9" || v.Label != "camera" {
		t.Fatal(v)
	}
}
func TestPhotoValidation(t *testing.T) {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 3)))
	m := Map{Photo: "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()), Pins: []Pin{{IP: "127.0.0.1", X: 0, Y: 1}}}
	if e := m.Validate(); e != nil {
		t.Fatal(e)
	}
	m.Pins[0].X = math.NaN()
	if m.Validate() == nil {
		t.Fatal("nan")
	}
	m.Pins = nil
	m.Photo = "data:image/svg+xml;base64,PHN2Zy8+"
	if m.Validate() == nil {
		t.Fatal("active content")
	}
}
