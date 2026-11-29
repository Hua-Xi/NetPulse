package monitor

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"

	"netpulse/internal/mtr"
)

var background = color.RGBA{R: 15, G: 24, B: 34, A: 255}
var grid = color.RGBA{R: 44, G: 63, B: 78, A: 255}
var latency = color.RGBA{R: 87, G: 228, B: 184, A: 255}
var loss = color.RGBA{R: 248, G: 107, B: 122, A: 255}
var mark = color.RGBA{R: 245, G: 186, B: 95, A: 255}

func line(img *image.RGBA, x0, y0, x1, y1 int, c color.Color) {
	d := max(abs(x1-x0), abs(y1-y0))
	if d == 0 {
		img.Set(x0, y0, c)
		return
	}
	for i := 0; i <= d; i++ {
		img.Set(x0+(x1-x0)*i/d, y0+(y1-y0)*i/d, c)
	}
}
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func WritePNG(path string, frames []Frame, target int, at int64, marks []Bookmark) error {
	const width, height = 1000, 420
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(img, img.Bounds(), &image.Uniform{C: background}, image.Point{}, draw.Src)
	for y := 40; y <= 360; y += 80 {
		line(img, 45, y, 955, y, grid)
	}
	for x := 45; x <= 955; x += 91 {
		line(img, x, 40, x, 360, grid)
	}
	m := 1.
	for _, f := range frames {
		if f.Time < at-59 || f.Time > at {
			continue
		}
		for _, v := range f.Readings {
			if v.Target == target && v.Label == "主探测" {
				m = math.Max(m, v.Metrics.Max)
			}
		}
	}
	xOf := func(t int64) int { return 45 + int(t-(at-59))*910/59 }
	yOf := func(ms float64) int { return 360 - int(310*ms/m) }
	prevX, prevY := -1, 0
	var prevT int64
	for _, f := range frames {
		if f.Time < at-59 || f.Time > at {
			continue
		}
		for _, r := range f.Readings {
			if r.Target != target || r.Label != "主探测" {
				continue
			}
			v := r.Metrics
			x := xOf(f.Time)
			if v.Loss > 0 {
				line(img, x, 360, x, 360-int(v.Loss*.45), loss)
			}
			if v.Received > 0 {
				y := yOf(v.Median)
				line(img, x, yOf(v.Min), x, yOf(v.Max), grid)
				draw.Draw(img, image.Rect(x-2, y-2, x+3, y+3), &image.Uniform{C: latency}, image.Point{}, draw.Src)
				if prevX >= 0 && f.Time == prevT+1 {
					line(img, prevX, prevY, x, y, latency)
				}
				prevX, prevY, prevT = x, y, f.Time
			} else {
				prevX = -1
			}
		}
	}
	for _, v := range marks {
		if v.Time >= at-59 && v.Time <= at {
			x := xOf(v.Time)
			line(img, x, 40, x, 360, mark)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = png.Encode(f, img); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	return f.Close()
}
func saveTrace(path string, s mtr.Snapshot, traceErr error, privacy bool) error {
	message := ""
	if traceErr != nil {
		message = traceErr.Error()
	}
	if privacy {
		s.Target = "[已隐藏]"
		s.Hops = append([]mtr.Hop(nil), s.Hops...)
		for i := range s.Hops {
			if s.Hops[i].Address != "*" {
				s.Hops[i].Address = "[已隐藏]"
			}
		}
		s.RouteChanges = nil
		if message != "" {
			message = "追踪提前结束，部分结果已保留"
		}
	}
	data, err := json.MarshalIndent(struct {
		Trace mtr.Snapshot `json:"trace"`
		Error string       `json:"error,omitempty"`
	}{s, message}, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
