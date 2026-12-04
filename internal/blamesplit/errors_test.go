package blamesplit

import (
	"context"
	"net"
	"net/url"
	"strings"
	"syscall"
	"testing"
)

func TestDiagnosticErrorDoesNotExposeSocketText(t *testing.T) {
	for _, row := range []struct {
		err       error
		connected bool
		want      string
	}{
		{&net.OpError{Op: "dial", Net: "tcp", Err: syscall.Errno(10061)}, false, "目标设备拒绝连接"},
		{&url.Error{Op: "Get", URL: "http://test.invalid", Err: syscall.ECONNREFUSED}, false, "端口未开放"},
		{&net.OpError{Op: "dial", Net: "tcp", Err: syscall.Errno(10060)}, false, "连接目标超时"},
		{context.DeadlineExceeded, true, "等待握手或服务响应超时"},
		{&net.DNSError{Err: "no such host", Name: "example.invalid", IsNotFound: true}, false, "找不到目标域名"},
	} {
		text := diagnosticError(row.err, row.connected)
		if !strings.Contains(text, row.want) || strings.Contains(text, "invalid") || strings.Contains(text, "dial") {
			t.Fatalf("expected %s, got %s", row.want, text)
		}
	}
}

func TestClosedTargetRendersChineseError(t *testing.T) {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := ln.Addr().String()
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	result, err := Run(context.Background(), target)
	if err != nil || result.Connected || !strings.Contains(result.Error, "目标设备拒绝连接") {
		t.Fatalf("report=%+v error=%v", result, err)
	}
}
