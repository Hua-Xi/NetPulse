// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRecentSavedForBothEndsWithoutPIN(t *testing.T) {
	a, b := launch(t, "windows"), launch(t, "android")
	address := "127.0.0.1:" + strconv.Itoa(b.View().Self.Port)
	if _, err := a.Connect("http://" + address); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Send(address, "", "", "确认后保存对端地址", false); err != nil {
		t.Fatal(err)
	}
	item := await(t, b, "in", "pending", "文字")
	if err := b.Decide(item.ID, true); err != nil {
		t.Fatal(err)
	}
	await(t, a, "out", "done", "文字")
	for _, s := range []*Service{a, b} {
		rows := readRecent(s.dir)
		if len(rows) != 1 || !strings.HasPrefix(rows[0].Address, "127.0.0.1:") {
			t.Fatalf("recent peer missing: %+v", rows)
		}
		raw, err := os.ReadFile(filepath.Join(s.dir, "recent.json"))
		if err != nil || strings.Contains(string(raw), "pinHint") || strings.Contains(string(raw), "identity") {
			t.Fatalf("unexpected persistent peer fields: %s %v", raw, err)
		}
		if err := s.Forget(rows[0].Address); err != nil || len(readRecent(s.dir)) != 0 {
			t.Fatalf("peer was not removed: %v", err)
		}
	}
	a.mu.Lock()
	generation := a.ctx
	a.mu.Unlock()
	for i := 1; i <= 8; i++ {
		a.remember(generation, Peer{Name: "现场终端", OS: "android"}, fmt.Sprintf("192.168.1.%d:37921", i))
	}
	if rows := readRecent(a.dir); len(rows) != 6 || rows[0].Address != "192.168.1.8:37921" {
		t.Fatalf("recent items are not most-recent-first and bounded: %+v", rows)
	}
}

func TestFileQueueContinuesAfterCancelAndStagingFailure(t *testing.T) {
	a, b := launch(t, "windows"), launch(t, "android")
	address := "127.0.0.1:" + strconv.Itoa(b.View().Self.Port)
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte("field sample"), 0600); err != nil {
		t.Fatal(err)
	}
	files := []QueuedFile{{Name: "one.txt", Path: path}, {Name: "missing.txt", Problem: "无法读取文件"}, {Name: "three.txt", Path: path}}
	if err := a.QueueFiles(address, files); err != nil {
		t.Fatal(err)
	}
	await(t, b, "in", "pending", "one.txt")
	one := await(t, a, "out", "pending", "one.txt")
	view := a.View()
	if !view.Queue.Active || view.Queue.Current != 1 || view.Queue.Total != 3 || len(view.Items) != 1 {
		t.Fatalf("second transfer started early: %+v", view)
	}
	a.Cancel(one.ID)
	await(t, a, "out", "cancelled", "one.txt")
	three := await(t, b, "in", "pending", "three.txt")
	if err := b.Decide(three.ID, true); err != nil {
		t.Fatal(err)
	}
	await(t, a, "out", "done", "three.txt")
	deadline := time.Now().Add(time.Second)
	for a.View().Queue.Active && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if q := a.View().Queue; q.Active || q.Current != 3 || len(q.Problems) != 1 || !strings.Contains(q.Problems[0], "missing.txt") {
		t.Fatalf("queue did not finish independently: %+v", q)
	}
}
