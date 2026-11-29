//go:build windows

package toolbox

import (
	"context"
	"net"
	"os"
	"testing"
)

func TestLocalSocketSummaryReadsListeningAndRemotePorts(t *testing.T) {
	server, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer server.Close()
	conn, e := net.Dial("tcp4", server.Addr().String())
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	peer, e := server.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	rows, e := AllSockets(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	port := server.Addr().(*net.TCPAddr).Port
	listening, established := false, false
	for _, s := range rows {
		if s.PortInfo.PID != os.Getpid() {
			continue
		}
		if s.PortInfo.Port == port && s.State == "LISTEN" && s.RemotePort == 0 {
			listening = true
		}
		if s.RemotePort == port && s.State == "ESTABLISHED" {
			established = true
		}
	}
	if !listening || !established {
		t.Fatalf("listener %t remote port %t", listening, established)
	}
}
