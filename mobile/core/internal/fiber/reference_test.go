package fiber

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// Set NETPULSE_SOR_SAMPLES to the pyOTDR data folder for an independent compatibility check.
// https://github.com/sid5432/pyOTDR/tree/master/data
func TestPublicTraceExamples(t *testing.T) {
	dir := os.Getenv("NETPULSE_SOR_SAMPLES")
	if dir == "" {
		t.Skip("optional instrument traces")
	}
	for _, tc := range []struct {
		name         string
		version      string
		length, loss float64
		events       int
	}{
		{"demo_ab.sor", "1.00", 50727.876, 0, 5},
		{"M200_Sample_005_S13.sor", "1.00", 3787.226, 2.564, 5},
		{"sample1310_lowDR.sor", "2.00", 17065.447, 6.390, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, e := os.Open(filepath.Join(dir, tc.name))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			r, e := ParseSOR(f)
			if e != nil {
				t.Fatal(e)
			}
			if len(r.Events) != tc.events || r.Version != tc.version || math.Abs(tc.length-r.LengthM) > 0.01 || r.TotalLossDB == nil || *r.TotalLossDB != tc.loss || r.WavelengthNM != 1310 {
				t.Fatal(r.Summary())
			}
		})
	}
}
