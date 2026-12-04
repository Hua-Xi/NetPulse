// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"encoding/json"
	"net"
	"testing"

	"netpulse.mobile/internal/lanbench"
)

func TestLanBenchManualListenerLifecycle(t *testing.T) {
	f := openMeasureFixture(t, t.TempDir())
	var before, started, stopped lanbench.Status
	f.call("GET", "lanbench/status", nil, &before, 200)
	if before.Listener != nil {
		t.Fatal("打开测速页时不应启动接收端")
	}
	f.call("GET", "lanbench/receive-start", nil, nil, 405)
	f.call("POST", "lanbench/receive-start", map[string]string{"ip": "127.0.0.1"}, &started, 200)
	if started.Listener == nil || len(started.Listener.PIN) != 4 {
		t.Fatal("接收地址或四位校验码未返回")
	}
	var jobs map[string]bool
	f.call("GET", "activities", nil, &jobs, 200)
	if !jobs["lanbench-rx"] {
		t.Fatal("Android 前台服务未收到测速监听任务")
	}
	var detail []activityDetail
	raw := f.call("GET", "activities?details=1", nil, &detail, 200)
	var fields []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || len(detail) != 1 || detail[0].Kind != "lanbench-rx" || fields[0]["pin"] != nil {
		t.Fatalf("任务条未正确注册：%s", raw)
	}
	f.call("POST", "activities/stop", map[string]string{"kind": "lanbench-rx"}, nil, 200)
	f.call("GET", "lanbench/status", nil, &stopped, 200)
	if stopped.Listener != nil {
		t.Fatal("停止接收端后仍在运行")
	}
	addr, err := net.ResolveTCPAddr("tcp4", started.Listener.Address)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenTCP("tcp4", addr)
	if err != nil {
		t.Fatal("未释放监听端口", err)
	}
	listener.Close()
}
