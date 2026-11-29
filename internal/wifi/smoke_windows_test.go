package wifi

import (
	"context"
	"os"
	"testing"
	"time"
)

// Opt in on a Windows machine to exercise its local radio and location settings.
func TestLocalWindowsRadio(t *testing.T) {
	if os.Getenv("NETPULSE_NATIVE_WIFI_TEST") != "1" {
		t.Skip("optional local radio check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	r, e := Scan(ctx)
	if e != nil {
		t.Fatal(e)
	}
	v, e := Current(ctx)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("APs=%d connected=%v locationDenied=%v note=%s", len(r.APs), v.Connected, r.LocationDenied, r.Note)
}
