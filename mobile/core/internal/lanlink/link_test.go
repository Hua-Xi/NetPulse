package lanlink

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPairedTransferBothDirections(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	dir := t.TempDir()
	receiver, err := New(listener.Addr().String(), dir, netip.MustParsePrefix("127.0.0.1/24"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: receiver, ReadHeaderTimeout: time.Second}
	t.Cleanup(func() { server.Close() })
	go server.Serve(listener)
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	origin := "http://" + listener.Addr().String()
	scope := netip.MustParsePrefix("127.0.0.2/24")
	if conn, err := net.Listen("tcp4", "127.0.0.2:0"); err != nil {
		t.Skip("宿主机仅分配了一个回环地址")
	} else {
		conn.Close()
	}
	dxf := []byte("  0\r\nSECTION\r\n  2\r\nENTITIES\r\n  0\r\nENDSEC\r\n  0\r\nEOF\r\n")
	bad := "111111"
	if bad == receiver.Code() {
		bad = "222222"
	}
	if _, err := Exchange(ctx, origin, bad, "dxf", dxf, scope); err == nil {
		t.Fatal("wrong PIN accepted")
	}
	if _, err := Exchange(ctx, origin, receiver.Code(), "dxf", dxf, scope); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, names["dxf"])); err != nil || !bytes.Equal(got, dxf) {
		t.Fatal(got, err)
	}
	next := append([]byte("\xef\xbb\xbf"), dxf...)
	if err := os.WriteFile(filepath.Join(dir, names["dxf"]), next, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := Exchange(ctx, origin, receiver.Code(), "dxf", nil, scope); err != nil || !bytes.Equal(got, next) {
		t.Fatal(got, err)
	}
	if err := Validate("dxf", []byte("junk")); err == nil {
		t.Fatal("malformed DXF accepted")
	}
}
