package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/envcheck"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNativePinnedArgumentsAndParse(t *testing.T) {
	c := BatchConfig{Targets: "192.0.2.1-3", Exclude: "192.0.2.2", Preset: "camera", Ports: "80,81,443", ExcludePorts: "81"}
	opts := NativeOptions{Type: "udp", Trace: true, OS: true, Version: true, Scripts: []string{"http-title", "ssl-cert"}}
	run := func(_ context.Context, path string, args []string, stdin string) ([]byte, error) {
		if path != "fixture" || stdin != "192.0.2.1\n192.0.2.3\n" {
			t.Fatal(path, stdin)
		}
		joined := " " + strings.Join(args, " ") + " "
		for _, v := range []string{" -oX - ", " -iL - ", " -sU ", " -p 80,443 ", " --exclude-ports 81 ", " -sV ", " -O ", " --traceroute ", " --script http-title,ssl-cert "} {
			if !strings.Contains(joined, v) {
				t.Fatal(joined, v)
			}
		}
		return []byte(`<nmaprun><host><status state="up"/><address addr="192.0.2.1"/><ports><port protocol="tcp" portid="443"><state state="open"/><service name="https" product="lab" version="1.2"/><script id="ssl-cert" output="Lab cert"/></port></ports><os><osmatch name="Lab OS"/></os><hostscript><script id="smb-os-discovery" output="lab node"/></hostscript><trace><hop ttl="1" ipaddr="192.0.2.254" rtt="1.1"/></trace></host></nmaprun>`), nil
	}
	r, e := runNative(context.Background(), "fixture", c, opts, run)
	if e != nil {
		t.Fatal(e)
	}
	h := r.Hosts[0]
	if h.OS != "Lab OS" || len(h.Route) != 1 || len(h.Evidence) != 1 || h.Services[0].Version != "1.2" || len(h.Services[0].Evidence) != 1 {
		t.Fatal(h)
	}
	for _, f := range []string{"html", "csv", "xml", "json"} {
		b, e := Export(r, f)
		if e != nil || !strings.Contains(string(b), "Lab cert") || !strings.Contains(string(b), "192.0.2.254") {
			t.Fatal(f, e)
		}
	}
}
func TestNativeRejectsUnlistedInput(t *testing.T) {
	denied := func(context.Context, string, []string, string) ([]byte, error) {
		t.Fatal("executed rejected arguments")
		return nil, nil
	}
	for _, bad := range []string{"default", "safe", "../x.nse", "http-title,other", "--script-args", "x & calc"} {
		_, e := runNative(context.Background(), "fixture", BatchConfig{Targets: "127.0.0.1", Preset: "top100"}, NativeOptions{Type: "connect", Scripts: []string{bad}}, denied)
		if e == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"-g 53", "-f", "-sA", "--mtu", "--script=evil"} {
		_, e := runNative(context.Background(), "fixture", BatchConfig{Targets: "127.0.0.1"}, NativeOptions{Type: bad}, denied)
		if e == nil {
			t.Fatal(bad)
		}
	}
	for _, bad := range []string{"-iL", "127.0.0.1 & calc", "10.0.0.0/8"} {
		if _, e := runNative(context.Background(), "fixture", BatchConfig{Targets: bad}, NativeOptions{Type: "connect"}, denied); e == nil {
			t.Fatal(bad)
		}
	}
}
func TestNativeProcessFixture(t *testing.T) {
	switch os.Getenv("NETPULSE_NMAP_FIXTURE") {
	case "ok":
		fmt.Print("<nmaprun/>")
		os.Exit(0)
	case "slow":
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	path, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	args := []string{"-test.run=^TestNativeProcessFixture$"}
	t.Setenv("NETPULSE_NMAP_FIXTURE", "ok")
	b, e := executeNmap(context.Background(), path, args, "")
	if e != nil || string(b) != "<nmaprun/>" {
		t.Fatal(string(b), e)
	}
	t.Setenv("NETPULSE_NMAP_FIXTURE", "slow")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, e = executeNmap(ctx, path, args, ""); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}

func TestNativeInstalledLoopback(t *testing.T) {
	if _, e := envcheck.NmapPath(); e != nil {
		t.Skip("未安装可选 Nmap")
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	c := BatchConfig{Targets: "127.0.0.1", Preset: "no_ping", Ports: strconv.Itoa(l.Addr().(*net.TCPAddr).Port)}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, e := Native(ctx, c, NativeOptions{Type: "connect"})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Hosts) != 1 || len(r.Hosts[0].Services) != 1 || r.Hosts[0].Services[0].State != "open" {
		t.Fatal(r)
	}
}

func TestNativeDTORejectsUnknown(t *testing.T) {
	var o NativeOptions
	for _, s := range []string{`{"type":"connect","args":["--extra"]}`, `{"type":"udp","mtu":16}`} {
		if json.Unmarshal([]byte(s), &o) == nil {
			t.Fatal(s)
		}
	}
}
func TestNativeInstalledHTTPTitle(t *testing.T) {
	if _, e := envcheck.NmapPath(); e != nil {
		t.Skip("未安装可选 Nmap")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<title>NetPulse Asset QA</title>")
	}))
	defer srv.Close()
	c := BatchConfig{Targets: "127.0.0.1", Preset: "no_ping", Ports: strconv.Itoa(srv.Listener.Addr().(*net.TCPAddr).Port)}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	r, e := Native(ctx, c, NativeOptions{Type: "connect", Version: true, Scripts: []string{"http-title"}})
	if e != nil || len(r.Hosts) != 1 || len(r.Hosts[0].Services) != 1 || !strings.Contains(r.Hosts[0].Services[0].Title, "NetPulse Asset QA") {
		t.Fatal(e, r)
	}
}
