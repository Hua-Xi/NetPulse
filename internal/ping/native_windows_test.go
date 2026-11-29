//go:build windows

package ping

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsABI(t *testing.T) {
	if unsafe.Sizeof(ipOptionInformation{}) != 2*unsafe.Sizeof(uintptr(0)) || unsafe.Offsetof(ipOptionInformation{}.OptionsData) != unsafe.Sizeof(uintptr(0)) || echoReplySize != 28 || echo6ReplySize != 36 {
		t.Fatal("Windows ICMP ABI sizes changed")
	}
	a, e := sockaddr6Address("::1")
	if e != nil {
		t.Fatal(e)
	}
	if len(a) != 28 || binary.LittleEndian.Uint16(a[:2]) != 23 || a[23] != 1 {
		t.Fatalf("sockaddr_in6 layout %v", a)
	}
	for _, ip := range []string{"127.0.0.1", "::1"} {
		s := Probe(context.Background(), Config{Target: ip, TimeoutMS: 1000}, 1)
		if s.Status != "success" || !s.Responded || s.Address != ip {
			if ip == "::1" {
				t.Logf("IPv6 loopback unavailable on host: %+v", s)
				continue
			}
			t.Fatalf("native ABI/loopback failed %+v", s)
		}
	}
}

func TestNativeProbeClosesHandles(t *testing.T) {
	getCount := syscall.NewLazyDLL("kernel32.dll").NewProc("GetProcessHandleCount")
	count := func() uint32 {
		var n uint32
		ok, _, e := getCount.Call(^uintptr(0), uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			t.Fatal(e)
		}
		return n
	}
	// Prime the Go runtime's timer and OS-thread resources before counting.
	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 110*time.Millisecond)
		_ = Run(ctx, Config{Target: "127.0.0.1", IntervalMS: 50}, nil)
		cancel()
	}
	before := count()
	for i := 0; i < 50; i++ {
		s := Probe(context.Background(), Config{Target: "127.0.0.1"}, i)
		if s.Status != "success" {
			t.Fatal(s)
		}
	}
	after := count()
	if after > before+2 {
		t.Fatalf("native handles leaked: before=%d after=%d", before, after)
	}
}

func sockaddr6Address(s string) ([28]byte, error) {
	a, e := net.ResolveIPAddr("ip", s)
	if e != nil {
		return [28]byte{}, e
	}
	return sockaddr6(a)
}

func TestTCPRefusedPreservesWinsockCode(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	s := Probe(context.Background(), Config{Target: "127.0.0.1", Protocol: "tcp", Port: port, TimeoutMS: 1000}, 1)
	if s.Status == "success" || s.Code == 0 {
		t.Fatalf("refused TCP connection lost Winsock error code: %+v", s)
	}
}

func TestPackedIPv6ReplyDecoder(t *testing.T) {
	// Independent SDK layout fixture: address starts6, scope starts22, two
	// poison padding bytes follow it; IP_STATUS starts28. The poison bytes
	// ensure a naturally aligned scope-at24 parser cannot accidentally pass.
	buffer := []byte{
		0, 0, 0, 0, 0, 0,
		0xfe, 0x80, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1,
		4, 3, 2, 1, 0xaa, 0xbb,
		5, 0x2b, 0, 0, 42, 0, 0, 0,
	}
	address, code, err := parseEcho6Reply(buffer)
	if err != nil || address != "fe80::1%16909060" || code != 11013 {
		t.Fatalf("packed IPv6 reply decoded incorrectly: address%s code%d err%v", address, code, err)
	}
	if _, _, err = parseEcho6Reply(buffer[:35]); err == nil {
		t.Fatal("accepted truncated IPv6 response")
	}
	request, err := sockaddr6Address("fe80::1%17")
	if err != nil || binary.LittleEndian.Uint32(request[24:28]) != 17 {
		t.Fatalf("sockaddr source scope (unpacked request) wrong: %v %v", request, err)
	}
}

func TestNativeLoopbackUsesHighResolutionClock(t *testing.T) {
	for i := 0; i < 5; i++ {
		s := Probe(context.Background(), Config{Target: "127.0.0.1"}, i+1)
		if s.Status != "success" {
			t.Fatal(s)
		}
		if s.RTTMs <= 0 {
			t.Fatalf("native call lost its submillisecond elapsed time: %+v", s)
		}
		t.Logf("QPC IPv4 loopback RTT %.2f ms", s.RTTMs)
	}
}

func TestNativeConcurrentOptions(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "::1"} {
		t.Run(ip, func(t *testing.T) {
			if ip == "::1" && Probe(context.Background(), Config{Target: ip}, 1).Status != "success" {
				t.Skip("IPv6 loopback unavailable")
			}
			var wg sync.WaitGroup
			for w := 0; w < 16; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for n := 0; n < 12; n++ {
						s := Probe(context.Background(), Config{Target: ip, Size: 64 + n, TTL: 64, DF: ip == "127.0.0.1", TimeoutMS: 1500}, n+1)
						if s.Status != "success" {
							t.Errorf("loopback: %+v", s)
							return
						}
					}
				}()
			}
			wg.Wait()
		})
	}
}
