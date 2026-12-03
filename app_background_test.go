// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"net"
	"netpulse/internal/capture"
	"netpulse/internal/sessionbench"
	"strconv"
	"testing"
	"time"
)

func TestBackgroundSinkSurvivesObserverRecreation(t *testing.T) {
	a := NewApp()
	defer a.bench.shutdown()
	old, err := a.OpenSessionBench()
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	_, err = a.bench.manager.StartSink(sessionbench.SinkConfig{Listen: "127.0.0.1", BasePort: port, Ports: 1, Token: "123456", MaxConns: 8})
	if err != nil {
		t.Fatal(err)
	}
	current, err := a.OpenSessionBench()
	if err != nil {
		t.Fatal(err)
	}
	a.CloseSessionBench(old)
	resumed, err := a.SessionBenchStatus(current)
	if err != nil || !resumed.Sink.Running {
		t.Fatal(resumed, err)
	}
	a.StopSessionSink(current)
	again, err := net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
}
func TestCaptureSnapshotWindow(t *testing.T) {
	a := NewApp()
	a.console.started = time.Now()
	for i := 0; i < 2003; i++ {
		a.console.recent[i%len(a.console.recent)] = capture.Packet{Wire: i}
		a.console.count++
	}
	report := a.LastCapture()
	if len(report.Packets) != 2000 || report.Packets[0].Wire != 3 || report.Packets[1999].Wire != 2002 {
		t.Fatal("incorrect summary window")
	}
	report.Packets[0].Wire = 44
	if a.LastCapture().Packets[0].Wire != 3 {
		t.Fatal("mutable snapshot")
	}
}
