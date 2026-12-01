package ai

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAnswerUsesAuthenticatedTunnelForHTTPS(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("NETPULSE_AI_ROUTE", listener.Addr().String())
	secret := strings.Repeat("a1", 24)
	t.Setenv("NETPULSE_AI_ROUTE_TOKEN", secret)
	done := make(chan error, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		request, err := http.ReadRequest(bufio.NewReader(c))
		if err != nil {
			done <- err
			return
		}
		if request.Method != "CONNECT" || request.Host != "example.net:443" || request.Header.Get("X-NetPulse-Route-Token") != secret {
			t.Errorf("unexpected tunnel request: %s %s", request.Method, request.Host)
		}
		if _, err = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			done <- err
			return
		}
		var p [1]byte
		if _, err = io.ReadFull(c, p[:]); err == nil {
			_, err = c.Write(p[:])
		}
		done <- err
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	endpoint, _ := url.Parse("https://example.net/v1")
	c, err := answerDialer(endpoint)(ctx, "tcp", "example.net:443")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(time.Second))
	if _, err = c.Write([]byte("a")); err != nil {
		t.Fatal(err)
	}
	var reply [1]byte
	if _, err = io.ReadFull(c, reply[:]); err != nil || reply[0] != 'a' {
		t.Fatal(reply, err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
}
