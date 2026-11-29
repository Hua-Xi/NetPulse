package blamesplit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/envcheck"
	"strings"
	"testing"
)

func TestClassifyAndLocalHTTP(t *testing.T) {
	for _, bad := range []string{"", "ftp://foo", "http://a:b@localhost", "test:65536"} {
		if _, e := parse(bad); e == nil {
			t.Fatal(bad)
		}
	}
	if !strings.Contains(Judge(Report{IPs: []string{"::1"}, Connected: true, HTTP: 200, TTFB: 1250}), "首字节慢") {
		t.Fatal("timing classification")
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer s.Close()
	r, e := diagnose(context.Background(), s.URL, func() (envcheck.Link, error) { return envcheck.Link{}, nil })
	if e != nil || !r.Connected || r.HTTP != 503 || r.TTFB <= 0 {
		t.Fatal(r, e)
	}
}

func TestCanceledDiagnosisAndAmbiguousLoss(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, e := Run(ctx, "127.0.0.1"); e != context.Canceled {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		r    Report
		want string
	}{
		{Report{Local: Echo{Sent: 3, Received: 2}}, "本地网关"},
		{Report{}, "解析"},
		{Report{IPs: []string{"127.0.0.1"}}, "端口未连通"},
		{Report{IPs: []string{"127.0.0.1"}, Remote: Echo{Sent: 3}, Connected: true, HTTP: 200}, "未发现故障"},
	} {
		if !strings.Contains(Judge(tc.r), tc.want) {
			t.Fatal(tc)
		}
	}
}

func TestRoundedTimings(t *testing.T) {
	r := Report{Local: Echo{Mean: .8499999999999999, Spread: 1.23456}, Remote: Echo{Mean: .8499999999999999, Spread: 1.23456}, DNSMS: .8499999999999999, TCPMS: 1.23456, TLSMS: .8499999999999999, TTFB: 1.23456}
	r.roundTimings()
	if r.Local.Mean != .85 || r.Remote.Mean != .85 || r.Local.Spread != 1.235 || r.Remote.Spread != 1.235 || r.DNSMS != .85 || r.TLSMS != .85 || r.TCPMS != 1.235 || r.TTFB != 1.235 {
		t.Fatal(r)
	}
}
