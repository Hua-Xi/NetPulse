// SPDX-License-Identifier: GPL-3.0-only
package cctvprov

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
)

func TestCameraHTTPBypassesProxyAndClassifiesFailures(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")
	if transport, ok := camHTTP.Transport.(*http.Transport); !ok || transport.Proxy != nil {
		t.Fatal("camera client can use a system proxy")
	}
	for _, tc := range []struct {
		err  error
		want string
	}{
		{context.DeadlineExceeded, "超时"},
		{&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}, "拒绝连接"},
		{syscall.Errno(10061), "拒绝连接"},
		{syscall.EHOSTUNREACH, "不可达"},
		{syscall.Errno(10051), "不可达"},
		{&tls.CertificateVerificationError{Err: x509.UnknownAuthorityError{}}, "证书校验失败"},
	} {
		if got := ConnectionError(tc.err).Error(); !strings.Contains(got, tc.want) {
			t.Fatalf("network failure = %q, want %q", got, tc.want)
		}
	}
}
