package firewall

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestLocalWindowsPolicy(t *testing.T) {
	if os.Getenv("NETPULSE_NATIVE_FIREWALL_TEST") != "1" {
		t.Skip("optional local firewall check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, e := Check(ctx, "UDP", 514)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Profiles) != 3 {
		t.Fatal("missing policies")
	}
	t.Logf("networks=%d profiles=%d port=%d rules=%d", len(r.Networks), len(r.Profiles), r.Port, len(r.Rules))
}
