package handover

import (
	"fmt"
	"netpulse/internal/topology"
	"strings"
)

// DXF lets the recipient open the normalized project geometry in a CAD viewer.
func drawingDXF(d *topology.Drawing) []byte {
	var out strings.Builder
	put := func(code int, value any) { fmt.Fprintf(&out, "%d\r\n%v\r\n", code, value) }
	put(0, "SECTION")
	put(2, "HEADER")
	put(9, "$ACADVER")
	put(1, "AC1021")
	put(0, "ENDSEC")
	put(0, "SECTION")
	put(2, "ENTITIES")
	for _, s := range d.Shapes {
		typ := map[string]string{"line": "LINE", "poly": "LWPOLYLINE", "circle": "CIRCLE", "arc": "ARC", "text": "TEXT"}[s.Kind]
		put(0, typ)
		put(8, safe(s.Layer))
		switch s.Kind {
		case "poly":
			put(90, len(s.Points))
			if s.Closed {
				put(70, 1)
			}
			for _, p := range s.Points {
				put(10, p.X)
				put(20, p.Y)
				if p.Bulge != 0 {
					put(42, p.Bulge)
				}
			}
		default:
			p := s.Points[0]
			put(10, p.X)
			put(20, p.Y)
			switch s.Kind {
			case "line":
				put(11, s.Points[1].X)
				put(21, s.Points[1].Y)
			case "circle", "arc":
				put(40, s.Radius)
				if s.Kind == "arc" {
					put(50, s.Start)
					put(51, s.End)
				}
			case "text":
				put(40, s.Height)
				put(1, safe(s.Text))
				put(50, s.Start)
			}
		}
	}
	put(0, "ENDSEC")
	put(0, "EOF")
	return []byte(out.String())
}
