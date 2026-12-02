// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"bytes"
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFlagsDoNotExposeToken(t *testing.T) {
	t.Setenv("NETPULSE_SINK_TOKEN", "")
	const secret = "private-cli-test-token"
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 2},
		{[]string{"-token", secret, "-max-conns", "0"}, 2},
		{[]string{"-max-conns", secret}, 2},
		{[]string{"-token", secret, "-h"}, 0},
	} {
		var out bytes.Buffer
		if code := run(context.Background(), tc.args, &out, &out); code != tc.want {
			t.Errorf("exit %d, want %d", code, tc.want)
		}
		if strings.Contains(out.String(), secret) {
			t.Fatal("token found in command output")
		}
	}
}

type readyWriter struct{ ready chan struct{} }

func (w readyWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("接收端已就绪")) {
		close(w.ready)
	}
	return len(p), nil
}

func TestStopReleasesListener(t *testing.T) {
	reservation, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := reservation.Addr().(*net.TCPAddr)
	reservation.Close()
	t.Setenv("NETPULSE_SINK_TOKEN", "943526")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ready := make(chan struct{})
	done := make(chan int, 1)
	var diagnostics bytes.Buffer
	go func() {
		done <- run(ctx, []string{"-ports", "1", "-base-port", strconv.Itoa(address.Port)}, readyWriter{ready}, &diagnostics)
	}()
	select {
	case <-ready:
	case code := <-done:
		t.Fatalf("unexpected exit %d: %s", code, &diagnostics)
	case <-ctx.Done():
		t.Fatal("startup timed out")
	}
	client, err := net.DialTimeout("tcp4", address.String(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d: %s", code, &diagnostics)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown timed out")
	}
	listener, err := net.Listen("tcp4", address.String())
	if err != nil {
		t.Fatalf("cannot reuse port after stopping: %v", err)
	}
	listener.Close()
}
