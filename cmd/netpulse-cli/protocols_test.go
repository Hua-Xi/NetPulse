package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"sync"
	"testing"

	"netpulse/internal/session"
)

// Each case traverses flag parsing, the task manager, an actual loopback
// service, and final JSON, rather than testing protocol engines in isolation.
func TestCLIProtocolRoundTrips(t *testing.T) {
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("netpulse fixture")) }))
	defer web.Close()
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dns, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		udp.Close()
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	workers.Add(2)
	go func() {
		defer workers.Done()
		data := make([]byte, 4096)
		for {
			n, a, e := udp.ReadFrom(data)
			if e != nil {
				return
			}
			_, _ = udp.WriteTo(data[:n], a)
		}
	}()
	go func() {
		defer workers.Done()
		data := make([]byte, 4096)
		for {
			n, a, e := dns.ReadFrom(data)
			if e != nil {
				return
			}
			if n < 12 {
				continue
			}
			questionEnd := 12
			for questionEnd < n && data[questionEnd] != 0 {
				questionEnd += int(data[questionEnd]) + 1
			}
			questionEnd += 5
			if questionEnd > n {
				continue
			}
			response := append([]byte(nil), data[:questionEnd]...)
			binary.BigEndian.PutUint16(response[2:4], 0x8180)
			binary.BigEndian.PutUint16(response[6:8], 1)
			binary.BigEndian.PutUint16(response[8:10], 0)
			binary.BigEndian.PutUint16(response[10:12], 0)
			response = append(response, 0xc0, 0x0c, 0, 1, 0, 1, 0, 0, 0, 60, 0, 4, 127, 0, 0, 1)
			_, _ = dns.WriteTo(response, a)
		}
	}()
	defer func() { udp.Close(); dns.Close(); workers.Wait() }()
	udpPort := strconv.Itoa(udp.LocalAddr().(*net.UDPAddr).Port)
	dnsPort := strconv.Itoa(dns.LocalAddr().(*net.UDPAddr).Port)
	cases := [][]string{
		{"http", "-target", web.URL, "-keyword", "fixture", "-count", "1"},
		{"udp", "-target", "127.0.0.1", "-port", udpPort, "-payload", "fixture", "-count", "1"},
		{"dns", "-target", "127.0.0.1", "-port", dnsPort, "-dns-name", "fixture.test", "-dns-type", "A", "-count", "1"},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, []string{"ping", "-target", "127.0.0.1", "-count", "2", "-interval", "50"}, []string{"mtu", "-target", "127.0.0.1", "-min", "576", "-max", "1500"}, []string{"size", "-target", "127.0.0.1", "-start-size", "32", "-end-size", "64", "-step", "32", "-count", "1", "-interval", "50"}, []string{"sweep", "-targets", "127.0.0.1", "-concurrency", "2"}, []string{"mtr", "-target", "127.0.0.1", "-count", "1", "-max-hops", "3"})
	}
	for _, args := range cases {
		t.Run(args[0], func(t *testing.T) {
			var out, errout bytes.Buffer
			args = append(args, "-timeout", "1000", "-no-history")
			if err := run(args, &out, &errout); err != nil {
				t.Fatal(err, errout.String())
			}
			var s session.Session
			if err := json.Unmarshal(out.Bytes(), &s); err != nil {
				t.Fatal(err)
			}
			if s.State != "completed" {
				t.Fatalf("%+v", s)
			}
			switch s.Kind {
			case "ping":
				if s.Stats.Received < 1 {
					t.Fatal(s)
				}
			case "mtu":
				if s.MTUResult == nil || !s.MTUResult.Verified {
					t.Fatal(s)
				}
			case "size":
				if len(s.SizeResults) != 2 {
					t.Fatal(s)
				}
			case "sweep":
				if len(s.SweepResults) != 1 {
					t.Fatal(s)
				}
			case "mtr":
				if len(s.Hops) != 1 || !s.Hops[0].Reached {
					t.Fatal(s)
				}
			}
		})
	}
}
