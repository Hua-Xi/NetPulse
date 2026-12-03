package discovery

import (
	"context"
	"encoding/binary"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"testing"
	"time"
)

func TestProtocolSamples(t *testing.T) {
	samples := []struct{ p, s, ip, model string }{
		{"ONVIF", `<Envelope><Body><ProbeMatches><ProbeMatch><Scopes>onvif://www.onvif.org/hardware/IPC%20Lab</Scopes><XAddrs>http://10.2.3.4/onvif/device_service</XAddrs></ProbeMatch></ProbeMatches></Body></Envelope>`, "10.2.3.4", "IPC Lab"},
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
func TestDiscoveryPackets(t *testing.T) {
	ps, e := probes()
	if e != nil || len(ps) != 12 {
		t.Fatal(e)
	}
	for _, p := range ps {
		if (!net.ParseIP(p.group).IsMulticast() && p.group != "255.255.255.255") || len(p.data) == 0 {
			t.Fatal(p)
		}
	}
	if _, e := Run(context.Background(), Config{Index: -1, Seconds: 11}); e == nil {
		t.Fatal("duration")
	}
}
func ethernet(kind int, p []byte) []byte {
	b := make([]byte, 14)
	copy(b, []byte{255, 255, 255, 255, 255, 255, 0, 1, 2, 3, 4, 5})
	binary.BigEndian.PutUint16(b[12:], uint16(kind))
	return append(b, p...)
}
func TestPassiveMetadata(t *testing.T) {
	arp := []byte{0, 1, 8, 0, 6, 4, 0, 1, 0, 1, 2, 3, 4, 5, 10, 1, 1, 3, 0, 0, 0, 0, 0, 0, 10, 1, 1, 1}
	f := ethernet(0x806, arp)
	d, ok := Frame(f)
	if !ok || d.IP != "10.1.1.3" {
		t.Fatal(d)
	}
	lldp := ethernet(0x88cc, []byte{4, 4, 5, 'G', 'i', '1', 10, 3, 'S', 'W', '1', 0, 0})
	if d, ok = Frame(lldp); !ok || d.Model != "SW1" || d.Port != "Gi1" {
		t.Fatal(d)
	}
	cdp := ethernet(32, []byte{170, 170, 3, 0, 0, 12, 32, 0, 2, 60, 0, 0, 0, 3, 0, 7, 'G', 'i', '2', 0, 6, 0, 7, 'S', 'W', '2'})
	if d, ok = Frame(cdp); !ok || d.Model != "SW2" || d.Port != "Gi2" {
		t.Fatal(d)
	}
	for i := range f {
		Frame(f[:i])
	}
	if _, ok = Frame(ethernet(0x88cc, []byte{2, 255})); ok {
		t.Fatal("truncated TLV")
	}
}
func TestCancelledDiscovery(t *testing.T) {
	a, _ := Adapters()
	if len(a) == 0 {
		t.Skip("no multicast adapter")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	_, e := Run(ctx, Config{Index: a[0].Index, Seconds: 10})
	if e != context.Canceled || time.Since(start) > 2*time.Second {
		t.Fatal(e)
	}
}

func TestBoundSocketReceivesAndCancels(t *testing.T) {
	ifs, e := net.Interfaces()
	if e != nil {
		t.Fatal(e)
	}
	var nic *net.Interface
	for i := range ifs {
		if ifs[i].Flags&net.FlagLoopback != 0 {
			nic = &ifs[i]
			break
		}
	}
	if nic == nil {
		t.Skip("no loopback")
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
		if e == nil {
			_, e = server.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nSERVER: Local fixture\r\n\r\n"), peer)
		}
		replied <- e
	}()
	var got Device
	e = exchange(ctx, nic, net.IPv4(127, 0, 0, 1), probe{"SSDP", "127.0.0.1", server.LocalAddr().(*net.UDPAddr).Port, false, []byte("fixture")}, func(v Device) { got = v; cancel() })
	if sendErr := <-replied; sendErr != nil {
		t.Fatal(sendErr)
	}
	if e != nil || got.Model != "Local fixture" {
		t.Fatal(got, e)
	}
}
