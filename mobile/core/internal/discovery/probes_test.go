package discovery

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
	"net"
	"net/netip"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProtocolSamples(t *testing.T) {
	samples := []struct{ p, s, ip, model string }{
		{"ONVIF", `<Envelope><Body><ProbeMatches><ProbeMatch><Scopes>onvif://www.onvif.org/hardware/IPC%20Lab</Scopes><XAddrs>http://10.1.1.10/onvif/device_service</XAddrs></ProbeMatch></ProbeMatches></Body></Envelope>`, "10.1.1.10", "IPC Lab"},
		{"SADP", `<ProbeMatch><DeviceDescription>DS-Test</DeviceDescription><IPv4Address>10.2.3.4</IPv4Address><IPv4SubnetMask>255.255.255.0</IPv4SubnetMask><MAC>00-11-22-33-44-55</MAC><Activated>true</Activated></ProbeMatch>`, "10.2.3.4", "DS-Test"},
		{"DHIP", `{"params":{"deviceInfo":{"DeviceType":"IPC-Test","Mac":"00:11:22:33:44:55","IPv4Address":{"IPAddress":"10.2.3.4","SubnetMask":"255.255.255.0"}}}}`, "10.2.3.4", "IPC-Test"},
		{"SSDP", "HTTP/1.1 200 OK\r\nLOCATION: http://10.1.1.10/setup?secret=hidden\r\nSERVER: Camera/1\r\n\r\n", "10.1.1.10", "Camera/1"}}
	for _, v := range samples {
		b := []byte(v.s)
		if v.p == "DHIP" {
			header := make([]byte, 32)
			header[0] = 32
			copy(header[4:], "DHIP")
			binary.LittleEndian.PutUint32(header[24:], uint32(len(b)))
			binary.LittleEndian.PutUint32(header[16:], uint32(len(b)))
			b = append(header, b...)
		}
		ds := Parse(v.p, b, "10.1.1.10")
		if len(ds) != 1 || ds[0].IP != v.ip || ds[0].Model != v.model {
			t.Fatal(v.p, ds)
		}
		if v.p == "SSDP" && ds[0].URLs[0] != "http://10.1.1.10/setup" {
			t.Fatal(ds)
		}
		if v.p == "SADP" && (ds[0].Mask != "255.255.255.0" || ds[0].MAC != "00:11:22:33:44:55" || ds[0].Activation != "true") {
			t.Fatal(ds)
		}
	}
	m := dnsmessage.Message{Header: dnsmessage.Header{Response: true}, Answers: []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("lab.local."), Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{10, 1, 1, 10}}}}}
	b, e := m.Pack()
	if e != nil {
		t.Fatal(e)
	}
	if d := Parse("mDNS", b, "10.1.1.10"); len(d) != 1 || d[0].Model != "lab.local." {
		t.Fatal(d)
	}
	for _, p := range []string{"SADP", "ONVIF", "DHIP", "mDNS", "SSDP"} {
		for _, b := range [][]byte{nil, {0xc0, 0}, make([]byte, 33000), []byte("<Probe/>")} {
			if len(Parse(p, b, "192.0.2.2")) != 0 {
				t.Fatal(p)
			}
		}
	}
	if management("http://name:pass@192.0.2.3/x") != "" || management("file:///bad") != "" {
		t.Fatal("unsafe management URL")
	}
}
func TestONVIFDiscoveryOrigin(t *testing.T) {
	const peer = "192.168.10.40"
	raw := []byte(`<Envelope><Body><ProbeMatches><ProbeMatch>
<XAddrs>http://192.168.10.41/onvif http://camera.invalid:8080/onvif https://name:pass@192.168.10.40:8443/private https://192.168.10.40:8443/onvif/device_service?token=secret#private http://192.168.10.40:8888/onvif</XAddrs>
</ProbeMatch></ProbeMatches></Body></Envelope>`)
	found := Parse("ONVIF", raw, peer)
	if len(found) != 1 || found[0].IP != peer || found[0].ManagementURL != "https://192.168.10.40:8443" ||
		strings.Join(found[0].URLs, " ") != "https://192.168.10.40:8443 http://192.168.10.40:8888" {
		t.Fatalf("unexpected ONVIF discovery: %+v", found)
	}
	sadp := Device{IP: peer, Vendor: "海康威视", Protocols: []string{"SADP"}}
	later := Device{IP: peer, ManagementURL: "http://192.168.10.40:8000", Protocols: []string{"ONVIF"}}
	for _, batch := range [][]Device{{found[0], sadp, later}, {sadp, found[0], later}} {
		records := observations{}
		for _, observed := range batch {
			addRecord(records, observed)
		}
		result := records.devices(nil, "")[0]
		if len(records) != 1 || result.ManagementURL != found[0].ManagementURL ||
			result.Vendor != sadp.Vendor || !strings.Contains(result.Method, "ONVIF") || !strings.Contains(result.Method, "SADP") {
			t.Fatalf("unexpected merged device: %+v", result)
		}
		jsonData, err := json.Marshal(result)
		if err != nil || !strings.Contains(string(jsonData), `"managementUrl":"https://192.168.10.40:8443"`) {
			t.Fatal(string(jsonData), err)
		}
	}
}

func TestONVIFOriginValidation(t *testing.T) {
	for _, tc := range []struct{ source, raw, want string }{
		{"192.168.1.5", "http://192.168.1.5/onvif/device_service", "http://192.168.1.5"},
		{"169.254.1.5", "https://169.254.1.5:65535/test?secret=1", "https://169.254.1.5:65535"},
		{"192.168.1.5", "http://192.168.1.50:8080/", ""},
		{"192.168.1.5", "http://192.168.1.5.example:8080/", ""},
		{"192.168.1.5", "http://name:pass@192.168.1.5:80/", ""},
		{"192.168.1.5", "http://@192.168.1.5/", ""},
		{"192.168.1.5", "http://[192.168.1.5]:80/", ""},
		{"192.168.1.5", "rtsp://192.168.1.5:554/", ""},
		{"192.168.1.5", "http://192.168.1.5:0/", ""},
		{"192.168.1.5", "http://192.168.1.5:65536/", ""},
		{"192.168.1.5", "http://192.168.1.5:/", ""},
		{"192.168.1.5", "http://192.168.1.5:bad/", ""},
		{"192.168.1.5", `http://192.168.1.5/\example.com`, ""},
		{"8.8.8.8", "http://8.8.8.8/", ""},
	} {
		if got := onvifOrigin(tc.raw, netip.MustParseAddr(tc.source)); got != tc.want {
			t.Errorf("%q -> %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestDiscoveryPackets(t *testing.T) {
	ps, e := probes()
	if e != nil || len(ps) != 10 {
		t.Fatal(e)
	}
	for _, p := range ps {
		if (!net.ParseIP(p.group).IsMulticast() && p.group != localBroadcast) || len(p.data) == 0 {
			t.Fatal(p)
		}
		if (len(p.retry) > 0) != (p.name != "SSDP" && p.name != "MNDP" && p.name != "UBNT" && p.name != "TDP") {
			t.Fatal("wrong repeat policy", p.name)
		}
		if p.name == "ONVIF" && (!strings.Contains(string(p.data), "/discovery/Probe") ||
			!strings.Contains(string(p.retry), "/discovery/Probe") || string(p.data) == string(p.retry)) {
			t.Fatal("ONVIF needs a valid action and distinct request IDs")
		}
	}
}
func TestBoundSocketReceivesAndCancels(t *testing.T) {
	ifs, e := net.Interfaces()
	if e != nil && !errors.Is(e, syscall.EPERM) {
		t.Fatal(e)
	}
	var nic *net.Interface
	for i := range ifs {
		if ifs[i].Flags&net.FlagLoopback != 0 {
			nic = &ifs[i]
			break
		}
	}
	if nic == nil && e != nil {
		t.Log("interface enumeration denied; testing the explicit loopback address binding")
	}
	server, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	server.SetDeadline(time.Now().Add(3 * time.Second))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	replied := make(chan error, 1)
	go func() {
		var b [64]byte
		_, peer, e := server.ReadFromUDP(b[:])
		if e == nil && !peer.IP.Equal(net.IPv4(127, 0, 0, 1)) {
			e = errors.New("unexpected source address")
		}
		if e == nil {
			_, e = server.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nSERVER: Local fixture\r\n\r\n"), peer)
		}
		replied <- e
	}()
	var got Device
	e = exchange(ctx, nic, net.IPv4(127, 0, 0, 1), probe{
		name: "SSDP", group: "127.0.0.1", port: server.LocalAddr().(*net.UDPAddr).Port, data: []byte("fixture"),
	}, func(v Device) { got = v; cancel() })
	if sendErr := <-replied; sendErr != nil {
		t.Fatal(sendErr)
	}
	if e != nil || got.Model != "Local fixture" {
		t.Fatal(got, e)
	}
}

func TestDiscoveryExchangeSendsTwiceAndCancelsWithoutLateWork(t *testing.T) {
	for _, tc := range []struct {
		name          string
		cancelOnFirst bool
	}{
		{name: "second packet receives a reply"},
		{name: "cancel before second packet", cancelOnFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ip := net.IPv4(127, 0, 0, 1)
			server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			received := make(chan Device, 1)
			done := make(chan error, 1)
			defer func() {
				cancel()
				// Join even when an assertion fails.
				<-done
			}()
			p := probe{name: "SSDP", group: ip.String(), port: server.LocalAddr().(*net.UDPAddr).Port,
				data: []byte("first"), retry: []byte("second")}
			go func() {
				defer close(done)
				done <- exchange(ctx, nil, ip, p, func(d Device) { received <- d; cancel() })
			}()
			if err := server.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
				t.Fatal(err)
			}
			buf := make([]byte, 32)
			n, _, err := server.ReadFromUDP(buf)
			if err != nil || string(buf[:n]) != "first" {
				t.Fatalf("first packet %q: %v", buf[:n], err)
			}
			first := time.Now()
			if tc.cancelOnFirst {
				cancel()
			} else {
				n, peer, err := server.ReadFromUDP(buf)
				if err != nil || string(buf[:n]) != "second" || time.Since(first) < multicastInterval-100*time.Millisecond {
					t.Fatalf("second packet %q after %v: %v", buf[:n], time.Since(first), err)
				}
				if _, err := server.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nSERVER: second round\r\n\r\n"), peer); err != nil {
					t.Fatal(err)
				}
				select {
				case d := <-received:
					if d.Model != "second round" {
						t.Fatal(d)
					}
				case <-ctx.Done():
					select {
					case <-received: // The receiver cancels after delivering the reply.
					default:
						t.Fatal("second round reply was lost")
					}
				}
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(500 * time.Millisecond):
				t.Fatal("exchange did not exit after cancellation")
			}
			if err := server.SetReadDeadline(time.Now().Add(multicastInterval + 50*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if n, _, err := server.ReadFromUDP(buf); err == nil {
				t.Fatalf("packet sent after cancellation: %q", buf[:n])
			}
		})
	}
}

// A native Android snapshot supplies an index even when the Go process cannot
// look up an interface by name. Keep all fixture traffic on Linux loopback.
func TestDiscoveryWithNativeInterfaceIndexReceivesSADP(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux loopback multicast fixture")
	}
	rawIndex, err := os.ReadFile("/sys/class/net/lo/ifindex")
	if err != nil {
		t.Fatal(err)
	}
	index, err := strconv.Atoi(strings.TrimSpace(string(rawIndex)))
	if err != nil {
		t.Fatal(err)
	}
	nic := &net.Interface{Name: "android-fixture", Index: index}
	ip := net.IPv4(127, 0, 0, 1)
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 42, 71)}
	// Keep a reusable wildcard port reserved so parallel test processes cannot take it.
	port, err := net.ListenUDP("udp4", group)
	if err != nil {
		t.Fatal(err)
	}
	defer port.Close()
	group.Port = port.LocalAddr().(*net.UDPAddr).Port
	camera, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	defer camera.Close()
	packets := ipv4.NewPacketConn(camera)
	if err := packets.SetMulticastLoopback(true); err != nil {
		t.Fatal(err)
	}
	if err := packets.SetMulticastTTL(0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	var device Device
	done := make(chan error, 1)
	go func() {
		done <- exchange(ctx, nic, ip, probe{name: "SADP", group: group.IP.String(), port: group.Port, join: true, data: []byte("<Probe/>")}, func(d Device) { device = d; cancel() })
	}()
	defer cancel()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	reply := []byte("<ProbeMatch><IPv4Address>10.2.3.4</IPv4Address><MAC>00-11-22-33-44-55</MAC><DeviceDescription>DS-Test</DeviceDescription></ProbeMatch>")
	for {
		select {
		case err := <-done:
			if err != nil || device.IP != "10.2.3.4" || device.MAC != "00:11:22:33:44:55" {
				t.Fatalf("SADP discovery returned %+v (%v)", device, err)
			}
			return
		case <-ticker.C:
			if _, err := packets.WriteTo(reply, &ipv4.ControlMessage{Src: ip, IfIndex: index}, group); err != nil {
				cancel()
				<-done
				t.Fatal(err)
			}
		}
	}
}
