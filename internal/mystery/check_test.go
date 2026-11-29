package mystery

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestOfficeInputsAndCancel(t *testing.T) {
	for _, q := range []Request{{Mode: "cmd"}, {Target: "host;cmd"}, {Target: "https://u:p@server/share"}, {Target: "127.0.0.1/8"}, {ErrorCode: "arbitrary"}} {
		if _, e := Check(context.Background(), q); e == nil {
			t.Fatalf("accepted %+v", q)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Check(ctx, Request{Mode: "ipv6", Target: "127.0.0.1"}); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	for _, p := range []string{`*`, `\\server\*`, `\\server\share\dir`, `\\server\..`, `\\?\dev`, `\\server/path`} {
		if validShare(p) || Disconnect(context.Background(), p, true) == nil {
			t.Fatalf("unsafe share: %q", p)
		}
	}
	if p := `\\office-pc\财务 2026`; !validShare(p) || Disconnect(context.Background(), p, false) == nil {
		t.Fatal("confirmation required")
	}
}
func TestDualStackEvidence(t *testing.T) {
	for _, tc := range []struct {
		resolved, timeout bool
		want              int
	}{{true, true, 3}, {false, true, 2}, {true, false, 2}} {
		lookup := func(ctx context.Context, fam, domain string) ([]net.IP, error) {
			if fam == "ip6" {
				if !tc.resolved {
					return nil, nil
				}
				return []net.IP{net.ParseIP("2001:db8::1")}, nil
			}
			return []net.IP{net.ParseIP("192.0.2.1")}, nil
		}
		dial := func(ctx context.Context, n, a string) (time.Duration, error) {
			if tc.timeout && n == "tcp6" {
				return 0, context.DeadlineExceeded
			}
			return 0, nil
		}
		r := dualStack(context.Background(), "example.org", lookup, dial)
		if len(r.Findings) != tc.want {
			t.Fatalf("%+v", r.Findings)
		}
	}
}
