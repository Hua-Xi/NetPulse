// SPDX-License-Identifier: GPL-3.0-only
package lanbench

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"math"
	"net"
	"strings"
	"testing"
	"time"
)

func freePort(t *testing.T) int {
	t.Helper()
	tcp, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcp.Close()
	return tcp.Addr().(*net.TCPAddr).Port
}

func awaitClient(t *testing.T, m *Manager) ClientStatus {
	t.Helper()
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		v := m.Activity().Client
		if !v.Running {
			return v
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("测速未完成")
	return ClientStatus{}
}

func TestLoopback(t *testing.T) {
	var server, client Manager
	defer server.Close()
	defer client.Close()
	if err := server.StartReceiver("127.0.0.1", freePort(t)); err != nil {
		t.Fatal(err)
	}
	r := server.Status().Listener
	c := Config{Target: r.Address, PIN: r.PIN, Mode: "tcp", Direction: "both", Seconds: 5, Flows: 4, LimitMbps: 100}
	if err := client.Start(c); err != nil {
		t.Fatal(err)
	}
	v := awaitClient(t, &client)
	if v.Error != "" || v.Result == nil || v.Result.Download == nil || v.Result.Upload == nil || v.Result.Timing == nil || v.Result.Timing.Idle.Replies < 2 || v.Result.Timing.Load.Replies == 0 {
		t.Fatalf("TCP 丢失结果: %+v", v)
	}
	for _, r := range []*Reading{v.Result.Download, v.Result.Upload} {
		if r.Bytes == 0 || r.Average > 102 || r.Peak == 0 || r.Minimum > r.Peak || r.Seconds < 4.85 {
			t.Errorf("TCP 统计异常: %+v", r)
		}
	}
	c.Mode, c.Mbps = "udp", 10
	if err := client.Start(c); err != nil {
		t.Fatal(err)
	}
	v = awaitClient(t, &client)
	if v.Error != "" || v.Result == nil || v.Result.UDP == nil {
		t.Fatalf("UDP 丢失结果: %+v", v)
	}
	u := v.Result.UDP
	if u.Received == 0 || u.Average <= 0 || u.Average > 10.1 || u.Loss < 0 || u.Loss >= 100 || u.Bytes != uint64(u.Received)*packetSize {
		t.Fatalf("UDP 统计异常: %+v", u)
	}
}

func TestTCPLimit50Mbps(t *testing.T) {
	var server, client Manager
	defer server.Close()
	defer client.Close()
	if err := server.StartReceiver("127.0.0.1", freePort(t)); err != nil {
		t.Fatal(err)
	}
	receiver := server.Status().Listener
	cfg := Config{Target: receiver.Address, PIN: receiver.PIN, Mode: "tcp", Direction: "both", Seconds: 5, Flows: 4, LimitMbps: 50}
	if err := client.Start(cfg); err != nil {
		t.Fatal(err)
	}
	view := awaitClient(t, &client)
	if view.Error != "" || view.Result == nil || view.Result.Download == nil || view.Result.Upload == nil || view.Result.LimitMbps != 50 {
		t.Fatalf("50 Mbps 测速缺少结果: %+v", view)
	}
	for _, measurement := range []struct {
		name string
		rate float64
	}{
		{"下载", view.Result.Download.Average},
		{"上传", view.Result.Upload.Average},
	} {
		t.Logf("%s实测 %.2f Mbps", measurement.name, measurement.rate)
		if measurement.rate < 43 || measurement.rate > 51 {
			t.Errorf("%s实际 %.2f Mbps，预期接近 50 Mbps", measurement.name, measurement.rate)
		}
	}
}

func TestPairingAndRelease(t *testing.T) {
	var server, client Manager
	defer server.Close()
	defer client.Close()
	if server.Status().Listener != nil {
		t.Fatal("读取状态时开启了监听")
	}
	port := freePort(t)
	blocked, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Close()
	if err := server.StartReceiver("127.0.0.1", port); err != nil {
		t.Fatal(err)
	}
	r := server.Status().Listener
	if r.Port <= port {
		t.Fatal("TCP/UDP 端口冲突后未顺延")
	}
	c := Config{Target: r.Address, PIN: "0000", Mode: "tcp", Direction: "upload", Seconds: 30, Flows: 8}
	if c.PIN == r.PIN {
		c.PIN = "1111"
	}
	if err := client.Start(c); err != nil {
		t.Fatal(err)
	}
	if v := awaitClient(t, &client); !strings.Contains(v.Error, "校验码不正确") {
		t.Fatalf("%+v", v)
	}
	c.PIN = r.PIN
	holder, err := dial(context.Background(), c.Target, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	if err = holder.send(frame{Kind: "open", Protocol: protocol, PIN: c.PIN}); err != nil {
		t.Fatal(err)
	}
	if _, err = holder.require("ready"); err != nil {
		t.Fatal(err)
	}
	if err = client.Start(c); err != nil {
		t.Fatal(err)
	}
	if v := awaitClient(t, &client); !strings.Contains(v.Error, "正在测速") {
		t.Fatalf("%+v", v)
	}
	holder.Close()
	deadline := time.Now().Add(time.Second)
	for server.Status().Listener.Busy && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if err = client.Start(c); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for client.Activity().Client.Progress.Mbps == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if client.Activity().Client.Progress.Mbps == 0 {
		t.Fatal("测试流未启动")
	}
	started := time.Now()
	client.Stop()
	// Connect a fresh session only after cancellation reaches the receiver.
	for server.Status().Listener.Busy && time.Since(started) < time.Second {
		time.Sleep(5 * time.Millisecond)
	}
	if server.Status().Listener.Busy || client.Activity().Client.Running || time.Since(started) >= time.Second {
		t.Fatal("客户端未在一秒内释放会话")
	}
	server.StopReceiver()
	for _, kind := range []string{"tcp4", "udp4"} {
		if kind == "tcp4" {
			tcp, err := net.Listen(kind, r.Address)
			if err != nil {
				t.Fatal(err)
			}
			tcp.Close()
		} else {
			addr, _ := net.ResolveUDPAddr(kind, r.Address)
			udp, err := net.ListenUDP(kind, addr)
			if err != nil {
				t.Fatal(err)
			}
			udp.Close()
		}
	}
	if _, err = endpoint("8.8.8.8"); err == nil {
		t.Fatal("应只允许局域网测速")
	}
}

func TestIdleReceiverCloses(t *testing.T) {
	r, err := listen("127.0.0.1", freePort(t))
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	r.mu.Lock()
	r.lastActive = time.Now().Add(-idleTimeout)
	r.mu.Unlock()
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
		t.Fatal("空闲接收端未关闭")
	}
}

func TestUDPStatistics(t *testing.T) {
	u := newUDP(frame{Seconds: 5, Mbps: 10})
	at := time.Now()
	u.add(1, 0, at)
	u.add(4, int64(30*time.Millisecond), at.Add(40*time.Millisecond))
	u.add(2, int64(10*time.Millisecond), at.Add(50*time.Millisecond))
	u.add(2, int64(10*time.Millisecond), at.Add(90*time.Millisecond))
	u.add(99999, 0, at)
	r := u.result(5, 5)
	// D = 10 ms, then 30 ms. J = 0.625 + (30 - 0.625)/16.
	if r.Received != 3 || r.Loss != 40 || r.Reordered != 1 || math.Abs(r.Jitter-2.4609375) > 1e-9 || r.Bytes != 3600 {
		t.Fatalf("UDP 统计异常: %+v", r)
	}
}

func TestUDPResultAcceptsPacketsAboveNominal(t *testing.T) {
	receiver, err := listen("127.0.0.1", freePort(t))
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.close()
	control, err := dial(context.Background(), socketAddress(receiver.ip, receiver.port), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	if err := control.send(frame{Protocol: protocol, Kind: "open", PIN: receiver.code}); err != nil {
		t.Fatal(err)
	}
	if _, err := control.require("ready"); err != nil {
		t.Fatal(err)
	}
	// 30 seconds at 100 Mbps requires 3 billion bits, above int32's range.
	if err := control.send(frame{Kind: "phase", Phase: "udp", Seconds: 30, Mbps: 100}); err != nil {
		t.Fatal(err)
	}
	phase, err := control.require("phase")
	if err != nil {
		t.Fatal(err)
	}
	key, err := hex.DecodeString(phase.Key)
	if err != nil || len(key) != 16 {
		t.Fatalf("无效会话密钥: %v", err)
	}
	udp, err := net.DialUDP("udp4", nil, receiver.udp.LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()

	const sent = uint32(312500 + 3)
	packet := make([]byte, packetSize)
	copy(packet, key)
	binary.BigEndian.PutUint32(packet[16:20], sent)
	if _, err := udp.Write(packet); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for {
		receiver.mu.Lock()
		recorded := receiver.active.udp.highest == sent
		receiver.mu.Unlock()
		if recorded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("超出理论包数的序号未被接收端记录")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := control.send(frame{Kind: "udp-done", Sent: sent}); err != nil {
		t.Fatal(err)
	}
	reply, err := control.require("udp-result")
	if err != nil || reply.UDP == nil || reply.UDP.Sent != sent || reply.UDP.Received != 1 {
		t.Fatalf("对端未返回超出理论包数的统计: %+v，%v", reply.UDP, err)
	}
}

func TestLimited100MbpsDoesNotWarnAboutFastEthernet(t *testing.T) {
	result := Result{Download: &Reading{Average: 94}, LimitMbps: 100}
	estimate(&result)
	if result.FastEthernet || result.WeakMbps != 94 || result.Cameras4 != 17 {
		t.Fatalf("限速时仍须计算路数，但不能标为百兆降速：%+v", result)
	}
}

func TestCapacity(t *testing.T) {
	r := Result{Upload: &Reading{Average: 94}, Download: &Reading{Average: 800}}
	estimate(&r)
	if r.Cameras4 != 17 || r.Cameras8 != 8 || r.WeakMbps != 94 || !r.FastEthernet {
		t.Fatalf("%+v", r)
	}
	for _, item := range []struct {
		rate float64
		warn bool
	}{{79.99, false}, {80, true}, {98, true}, {98.01, false}} {
		v := Result{Upload: &Reading{Average: item.rate}}
		estimate(&v)
		if v.FastEthernet != item.warn {
			t.Errorf("百兆提醒边界 %.2f: %v", item.rate, v.FastEthernet)
		}
	}
}

func TestAirlockAndEchoTiming(t *testing.T) {
	var idle, load Timing
	idle.add(1, true)
	idle.add(3, true)
	load.add(88, true)
	load.add(120, true)
	load.add(0, false)
	combined := compareTiming(idle, load)
	if idle.Average != 2 || load.Peak != 120 || load.Jitter != 2 || load.Replies != 2 || !combined.Congested || math.Abs(load.Loss-100.0/3) > .001 {
		t.Fatalf("错误的带载 RTT 统计: %+v", combined)
	}
	if compareTiming(idle, idle).Congested {
		t.Fatal("稳定链路误报拥堵")
	}
	guard := guardTarget{ip: "192.168.3.6", baseline: 30 * time.Millisecond}
	if guard.check(90*time.Millisecond, nil) != nil {
		t.Fatal("恰好三倍时不应熔断")
	}
	if guard.check(91*time.Millisecond, nil) == nil {
		t.Fatal("应熔断高延迟")
	}
	if guard.check(0, context.DeadlineExceeded) != nil || guard.check(0, context.DeadlineExceeded) == nil {
		t.Fatal("须连续两次未回应")
	}
}

func TestGuardStopsActiveAssociation(t *testing.T) {
	var server, client Manager
	defer server.Close()
	defer client.Close()
	if err := server.StartReceiver("127.0.0.1", freePort(t)); err != nil {
		t.Fatal(err)
	}
	r := server.Status().Listener
	c := Config{Target: r.Address, Source: "127.0.0.1", Guards: []string{"127.0.0.2"}, PIN: r.PIN, Mode: "tcp", Direction: "upload", Seconds: 30, Flows: 4, LimitMbps: 50}
	echo := func(_ context.Context, _, _ string) (time.Duration, error) {
		// Guard baseline occupies the first two seconds. Keep responding
		// through the echo baseline and then fail two samples under load.
		if !client.Activity().Client.Running {
			return 0, context.Canceled
		}
		if client.Activity().Client.Progress.Phase == "upload" && client.Activity().Client.Progress.Elapsed > 0 {
			return 0, context.DeadlineExceeded
		}
		return 3 * time.Millisecond, nil
	}
	if err := client.StartGuarded(c, echo); err != nil {
		t.Fatal(err)
	}
	v := awaitClient(t, &client)
	if v.Error != "" || v.Result == nil || !strings.Contains(v.Result.Protection, "连续两次未回应") {
		t.Fatalf("%+v", v)
	}
	deadline := time.Now().Add(time.Second)
	for server.Activity().Listener.Busy && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if server.Activity().Listener.Busy {
		t.Fatal("熔断后对端仍占用会话")
	}
}
