package cctvprov

import (
	"context"
	"encoding/xml"
	"golang.org/x/net/ipv4"
	"net"
	"strings"
	"testing"
	"time"
)

func TestLocalMulticastCameraInquiry(t *testing.T) {
	const mac = "02:11:22:33:44:55"
	ifs, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var loop *net.Interface
	for i := range ifs {
		if ifs[i].Flags&net.FlagLoopback != 0 {
			loop = &ifs[i]
			break
		}
	}
	if loop == nil {
		t.Fatal("no loopback")
	}
	group := net.IPv4(239, 255, 79, 103)
	srv, err := net.ListenMulticastUDP("udp4", loop, &net.UDPAddr{IP: group})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	if err = ipv4.NewPacketConn(srv).SetMulticastLoopback(true); err != nil {
		t.Fatal(err)
	}
	client, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	p := ipv4.NewPacketConn(client)
	if err = p.SetMulticastInterface(loop); err != nil {
		t.Fatal(err)
	}
	if err = p.SetMulticastLoopback(true); err != nil {
		t.Fatal(err)
	}
	if err = p.SetMulticastTTL(0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	srv.SetDeadline(deadline)
	type query struct{ Uuid, Types string }
	in := make(chan query, 1)
	go func() {
		var q query
		buf := make([]byte, 1200)
		n, addr, e := srv.ReadFromUDP(buf)
		if e == nil && xml.Unmarshal(buf[:n], &q) == nil {
			for _, m := range []string{"02:11:22:33:44:99", mac} {
				srv.WriteToUDP([]byte("<ProbeMatch><Uuid>"+q.Uuid+"</Uuid><MAC>"+m+"</MAC><IPv4Address>127.0.0.1</IPv4Address><FutureFlag value='PRIVATE'>SECRET</FutureFlag></ProbeMatch>"), addr)
			}
		}
		in <- q
	}()
	r, e := inquireSocket(ctx, client, []*net.UDPAddr{{IP: group, Port: srv.LocalAddr().(*net.UDPAddr).Port}}, "127.0.0.1", mac)
	q := <-in
	if e != nil || q.Types != "inquiry" || q.Uuid == "" {
		t.Fatalf("multicast result %v %+v", e, q)
	}
	shown := strings.Join(r.Fields, " ")
	if !strings.Contains(shown, "ProbeMatch/FutureFlag") || strings.Contains(shown, "SECRET") || strings.Contains(shown, "PRIVATE") {
		t.Fatal(shown)
	}
}

func TestInquiryCorrelatesAndRejectsIncompleteXML(t *testing.T) {
	const m = "02:11:22:33:44:55"
	xml := `<Other><MAC>02:11:22:33:44:55</MAC><Uuid>ABC</Uuid><IPv4Address>192.0.2.5</IPv4Address><Detail>private</Detail></Other>`
	for _, v := range []string{strings.Replace(xml, m, "02:11:22:33:44:99", 1), strings.Replace(xml, "ABC", "DEF", 1), xml + "<B/>", xml[:30]} {
		if _, ok := readInquiry([]byte(v), "192.0.2.5", m, "ABC"); ok {
			t.Fatal("accepted unrelated/invalid reply")
		}
	}
	r, ok := readInquiry([]byte(xml), "192.0.2.5", m, "ABC")
	if !ok || !strings.Contains(r.Message, "其他格式") {
		t.Fatal(r)
	}
	refused := strings.Replace(xml, "<Detail>", "<Result>denied</Result><Detail>", 1)
	r, ok = readInquiry([]byte(refused), "192.0.2.5", m, "ABC")
	if !ok || !strings.Contains(r.Message, "拒绝") {
		t.Fatal(r)
	}
}
