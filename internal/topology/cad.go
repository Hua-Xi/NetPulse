package topology

import (
	"errors"
	"math"
)

type Vertex struct {
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Bulge float64 `json:"bulge,omitempty"`
}
type Shape struct {
	Kind   string   `json:"kind"`
	Layer  string   `json:"layer"`
	Points []Vertex `json:"points"`
	Closed bool     `json:"closed,omitempty"`
	Radius float64  `json:"radius,omitempty"`
	Start  float64  `json:"start,omitempty"`
	End    float64  `json:"end,omitempty"`
	Height float64  `json:"height,omitempty"`
	Text   string   `json:"text,omitempty"`
}
type Drawing struct {
	Shapes []Shape  `json:"shapes"`
	Hidden []string `json:"hidden"`
}

func (d *Drawing) validate() error {
	bad := errors.New("CAD 底图数据无效或超出容量")
	if len(d.Shapes) == 0 || len(d.Shapes) > 12000 || len(d.Hidden) > 256 {
		return bad
	}
	layers := map[string]bool{}
	count, total := 0, 0
	valid := func(v float64) bool { return !math.IsNaN(v) && math.Abs(v) <= 1e10 }
	for _, s := range d.Shapes {
		layers[s.Layer] = true
		count += len(s.Points)
		total += len(s.Text) + len(s.Layer)
		if len(s.Layer) > 200 || len(s.Text) > 4096 || count > 60000 || total > 1<<20 || len(layers) > 256 {
			return bad
		}
		for _, p := range s.Points {
			if !valid(p.X) || !valid(p.Y) || !valid(p.Bulge) {
				return bad
			}
		}
		if !valid(s.Radius) || !valid(s.Height) || !valid(s.Start) || !valid(s.End) {
			return bad
		}
		switch s.Kind {
		case "line", "poly":
			if len(s.Points) < 2 {
				return bad
			}
		case "circle", "arc":
			if len(s.Points) != 1 || s.Radius <= 0 {
				return bad
			}
		case "text":
			if len(s.Points) != 1 || s.Height <= 0 {
				return bad
			}
		default:
			return bad
		}
	}
	for _, l := range d.Hidden {
		if !layers[l] {
			return bad
		}
	}
	return nil
}
