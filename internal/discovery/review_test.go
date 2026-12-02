package discovery

import (
	"context"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"testing"
	"time"
)

func TestEnumerationAndLegacyLabels(t *testing.T) {
	service := dnsmessage.MustNewName("_nearbypresence._tcp.local.")
	msg := dnsmessage.Message{Header: dnsmessage.Header{Response: true},
		Answers: []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("_services._dns-sd._udp.local."), Class: dnsmessage.ClassINET}, Body: &dnsmessage.PTRResource{PTR: service}}}}
	pack := func() []byte {
		b, e := msg.Pack()
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	if d := Parse("mDNS", pack(), "192.0.2.1"); len(d) != 0 {
		t.Fatal(d)
	}
	msg.Additionals = []dnsmessage.Resource{{Header: dnsmessage.ResourceHeader{Name: dnsmessage.MustNewName("printer.local."), Class: dnsmessage.ClassINET}, Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}}}}
	if d := Parse("mDNS", pack(), "192.0.2.1"); len(d) != 1 || d[0].Model != "printer.local." {
		t.Fatal(d)
	}
	if d := Parse("SSDP", []byte("HTTP/1.1 200 OK\r\nSERVER: vxWorks/5.5 UPnP/1.0 TL-XDR3010易展版/7.0\r\n\r\n"), "192.0.2.1"); len(d) != 1 || d[0].Model != "TL-XDR3010易展版" {
		t.Fatal(d)
	}
	legacy := Device{Model: "_IPP._UDP.LOCAL.", IP: "192.0.2.1", Protocols: []string{"mDNS"}}
	base := Result{Index: 1, Devices: []Device{legacy}}
	if m := Merge(base, base); len(m.Devices) != 0 {
		t.Fatal(m)
	}
	legacy.MAC = "02:00:00:00:00:01"
	if m := Merge(base, Result{Index: 1, Devices: []Device{legacy}}); len(m.Devices) != 1 || m.Devices[0].Model != "" {
		t.Fatal(m)
	}
}
func TestSecondDiscoveryDatagramRecoversLostFirstRequest(t *testing.T) {
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var nic *net.Interface
	for i := range interfaces {
		if interfaces[i].Flags&net.FlagLoopback != 0 {
			nic = &interfaces[i]
			break
		}
	}
	if nic == nil {
		t.Skip("no loopback interface")
	}
	ip := net.IPv4(127, 0, 0, 1)
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	peerErr := make(chan error, 1)
	elapsed := make(chan time.Duration, 1)
	go func() {
		server.SetReadDeadline(time.Now().Add(3 * time.Second))
		b := make([]byte, 16)
		_, _, err := server.ReadFromUDP(b)
		start := time.Now()
		if err == nil {
			var peer *net.UDPAddr
			_, peer, err = server.ReadFromUDP(b)
			elapsed <- time.Since(start)
			if err == nil {
				_, err = server.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nSERVER: recovered\r\n\r\n"), peer)
			}
		}
		peerErr <- err
	}()
	var result string
	err = exchange(ctx, nic, ip, probe{"SSDP", "127.0.0.1", server.LocalAddr().(*net.UDPAddr).Port, false, []byte("discovery")}, func(d Device) { result = d.Model; cancel() })
	if send := <-peerErr; send != nil || err != nil || result != "recovered" {
		t.Fatal(send, err, result)
	}
	if interval := <-elapsed; interval < 580*time.Millisecond || interval > 2*time.Second {
		t.Fatal(interval)
	}
}
