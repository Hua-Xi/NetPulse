package main

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"netpulse/internal/session"
)

func TestVersionMatchesReleaseAndHelp(t *testing.T) {
	want, err := os.ReadFile(filepath.Join("..", "..", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	var out, errout bytes.Buffer
	if err := run([]string{"version"}, &out, &errout); err != nil || !bytes.Equal(bytes.TrimSpace(out.Bytes()), bytes.TrimSpace(want)) {
		t.Fatalf("version = %q, want %q, error %v", out.String(), want, err)
	}
	out.Reset()
	usage(&out)
	if !bytes.HasPrefix(out.Bytes(), []byte("NetPulse "+version+" ")) {
		t.Fatalf("help does not display release %s", version)
	}
}

func TestCLIValidation(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	for _, args := range [][]string{{"oops"}, {"ping", "-target", ""}, {"sweep", "-targets", "10.0.0.0/8", "-no-history"}, {"ping", "-target", "127.0.0.1", "-interval", "1", "-no-history"}, {"tcping", "-target", "127.0.0.1", "-port", "70000", "-no-history"}, {"ping", "-dscp", "64"}, {"ping", "-fallback-ports", "no"}} {
		var out, errout bytes.Buffer
		if err := run(args, &out, &errout); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
func TestCLITCPAndExport(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			c.Close()
		}
	}()
	defer func() { listener.Close(); wg.Wait() }()
	dir := t.TempDir()
	var out, errout bytes.Buffer
	args := []string{"tcping", "-target", "127.0.0.1", "-port", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port), "-count", "2", "-interval", "50", "-timeout", "100", "-no-history", "-export", filepath.Join(dir, "report.html"), "-format", "html"}
	if err := run(args, &out, &errout); err != nil {
		t.Fatal(err, errout.String())
	}
	var s session.Session
	if err = json.Unmarshal(out.Bytes(), &s); err != nil {
		t.Fatal(err, out.String())
	}
	if s.Stats.Received != 2 {
		t.Fatal(s.Stats)
	}
	report, err := os.ReadFile(filepath.Join(dir, "report.html"))
	if err != nil || !bytes.Contains(report, []byte("NetPulse")) {
		t.Fatal(err)
	}
}
