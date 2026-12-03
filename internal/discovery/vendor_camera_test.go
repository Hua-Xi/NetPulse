package discovery

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

func TestVendorCameraUDP(t *testing.T) {
	list, e := probes()
	if e != nil {
		t.Fatal(e)
	}
	ifaces, e := net.Interfaces()
	if e != nil {
		t.Fatal(e)
	}
	var nic *net.Interface
	for i := range ifaces {
		if ifaces[i].Flags&net.FlagLoopback != 0 {
			nic = &ifaces[i]
			break
		}
	}
	if nic == nil {
		t.Skip("loopback is unavailable")
	}
	for _, probe := range list {
		var file string
		var wantPort int
		switch probe.name {
		case "TDP":
			file, wantPort = "tdp-response.bin", 20002
		case "Uniview":
			file, wantPort = "unv-response.xml", 3702
		case "Xiongmai":
			file, wantPort = "xm-response.bin", 34569
		default:
			continue
		}
		t.Run(probe.name, func(t *testing.T) {
			p := probe
			if p.port != wantPort || p.group != "255.255.255.255" || p.join {
				t.Fatalf("destination %s:%d", p.group, p.port)
			}
			raw, e := os.ReadFile("testdata/" + file)
			if e != nil {
				t.Fatal(e)
			}
			loop := net.IPv4(127, 0, 0, 1)
			server, e := net.ListenUDP("udp4", &net.UDPAddr{IP: loop})
			if e != nil {
				t.Fatal(e)
			}
			defer server.Close()
			ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
			defer stop()
			server.SetDeadline(time.Now().Add(3 * time.Second))
			complete := make(chan error, 1)
			go func() {
				buf := make([]byte, 2048)
				n, peer, e := server.ReadFromUDP(buf)
				if e == nil {
					switch p.name {
					case "TDP":
						if hex.EncodeToString(buf[:n]) != "020000010000000000000000463cb5d3" {
							e = errors.New("unexpected TDP query")
						}
					case "Xiongmai":
						if hex.EncodeToString(buf[:n]) != "ff00000000000000000000000000fa0500000000" {
							e = errors.New("unexpected XM query")
						}
					case "Uniview":
						var req struct {
							Action string `xml:"Header>Action"`
							Type   string `xml:"Body>UniviewProbe>Types"`
						}
						if xml.Unmarshal(buf[:n], &req) != nil || req.Action != wsDiscovery+"/Probe" || req.Type != "dn:NetworkVideoTransmitter" {
							e = errors.New("unexpected Uniview query")
						}
					}
				}
				if e == nil {
					_, e = server.WriteToUDP(buf[:n], peer)
				} // ignore our own request
				if e == nil {
					_, e = server.WriteToUDP(raw, peer)
				}
				if e == nil {
					_, e = server.WriteToUDP(raw, peer)
				}
				complete <- e
			}()
			p.group, p.port = loop.String(), server.LocalAddr().(*net.UDPAddr).Port
			var rows []Device
			e = exchange(ctx, nic, loop, p, func(d Device) {
				rows = append(rows, d)
				if len(rows) == 2 {
					stop()
				}
			})
			if se := <-complete; se != nil {
				t.Fatal(se)
			}
			if e != nil || len(rows) != 2 {
				t.Fatalf("%+v: %v", rows, e)
			}
			merged := Merge(Result{}, Result{Devices: rows, Rounds: 1})
			if len(merged.Devices) != 1 {
				t.Fatal(merged)
			}
			d := merged.Devices[0]
			if d.IP != loop.String() || d.MAC != "02:00:00:00:00:09" || len(d.Protocols) == 0 || d.Protocols[0] != p.name || (p.name == "TDP" && (len(d.Protocols) != 2 || d.Protocols[1] != "L2-TDP")) {
				t.Fatal(d)
			}
			switch p.name {
			case "TDP":
				if d.Vendor != "TP-LINK" || d.Model != "C100" || d.Firmware != "1.3.14" || d.Serial != "" {
					t.Fatal(d)
				}
			case "Uniview":
				if d.Vendor != "宇视" || d.Model != "IPC-Test" || d.Serial != "TEST09" || d.HTTPPort != "81" {
					t.Fatal(d)
				}
			case "Xiongmai":
				if d.Vendor != "雄迈" || d.SDKPort != "34567" || d.DefaultGateway != "192.0.2.1" || d.Mask != "255.255.255.0" || d.HTTPPort != "81" {
					t.Fatal(d)
				}
			}
			if got := Parse(p.name, raw, "192.0.2.15"); len(got) != 0 {
				t.Fatalf("accepted a different sender's address: %+v", got)
			}
			for _, bad := range [][]byte{p.data, raw[:len(raw)/2], bytes.Repeat([]byte{0}, 33000)} {
				if len(Parse(p.name, bad, "127.0.0.1")) != 0 {
					t.Fatal("accepted invalid frame")
				}
			}
			if p.name != "Uniview" {
				for _, offset := range []int{0, 15} {
					damaged := bytes.Clone(raw)
					damaged[offset] ^= 1
					if len(Parse(p.name, damaged, loop.String())) != 0 {
						t.Fatal("accepted damaged header")
					}
				}
			}
		})
	}
}
