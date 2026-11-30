package topology

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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

func TestResetMountsAfterReload(t *testing.T) {
	var g Graph
	for _, id := range []string{"gw", "manual-switch", "spare", "port/new"} {
		g.Add(Node{ID: id})
	}
	g.Add(Node{ID: "camera", Parent: "gw"})
	g.Add(Node{ID: "pc", Parent: "gw"})
	for _, id := range []string{"camera", "pc"} {
		if err := g.Mount(id, "manual-switch"); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Mount("camera", "spare"); err != nil {
		t.Fatal(err)
	}
	g.Add(Node{ID: "camera", Parent: "port/new", Evidence: "LLDP"})
	g.Add(Node{ID: "camera", Parent: "gw", Evidence: "ARP"})
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	var reopened Graph
	if err = json.Unmarshal(raw, &reopened); err != nil {
		t.Fatal(err)
	}
	if err = reopened.ResetMounts("camera", false); err != nil {
		t.Fatal(err)
	}
	if n := reopened.Nodes["camera"]; n.Manual || n.AutoParent != "" || n.Parent != "port/new" {
		t.Fatal(n)
	}
	if n := reopened.Nodes["pc"]; !n.Manual || n.Parent != "manual-switch" {
		t.Fatal(n)
	}
	if reopened.ResetMounts("camera", false) == nil {
		t.Fatal("expected a manual mount")
	}
	if err = reopened.ResetMounts("", true); err != nil {
		t.Fatal(err)
	}
	if n := reopened.Nodes["pc"]; n.Manual || n.Parent != "gw" {
		t.Fatal(n)
	}
}
func TestResetInvalidHistoricalMounts(t *testing.T) {
	g := Graph{Nodes: map[string]Node{
		"legacy":  {ID: "legacy", Manual: true, Parent: "anchor"},
		"missing": {ID: "missing", Manual: true, AutoParent: "deleted"},
		"a":       {ID: "a", Manual: true, AutoParent: "b"},
		"b":       {ID: "b", Manual: true, AutoParent: "a"},
	}}
	if err := g.ResetMounts("", true); err != nil {
		t.Fatal(err)
	}
	for id, n := range g.Nodes {
		if n.Manual || g.cycle(id, n.Parent) {
			t.Fatal(n)
		}
	}
	for _, id := range []string{"legacy", "missing"} {
		if g.Nodes[id].Parent != "" {
			t.Fatal(g.Nodes[id])
		}
	}
}
