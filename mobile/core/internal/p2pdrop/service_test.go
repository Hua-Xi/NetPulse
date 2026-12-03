// SPDX-License-Identifier: GPL-3.0-only
package p2pdrop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func launch(t *testing.T, platform string) *Service {
	t.Helper()
	s := new(Service)
	if err := s.Start(t.TempDir(), "test", platform, "1"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	return s
}
func await(t *testing.T, s *Service, dir, status, name string) Item {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		for _, v := range s.View().Items {
			if v.Direction == dir && v.Status == status && v.Name == name {
				return v
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("missing %s: %+v", status, s.View().Items)
	return Item{}
}
func TestTransferWithoutDiscovery(t *testing.T) {
	a, b := launch(t, "windows"), launch(t, "android")
	target := "127.0.0.1:" + strconv.Itoa(b.View().Self.Port)
	if peer, e := a.Connect(target); e != nil || peer.OS != "android" {
		t.Fatal(peer, e)
	}
	// No beacon/peer list is consulted for this path.
	b.Auto(true)
	if _, e := a.Send(target, "", "", "需要手动接收", false); e != nil {
		t.Fatal(e)
	}
	req := await(t, b, "in", "pending", "文字")
	if e := b.Decide(req.ID, true); e != nil {
		t.Fatal(e)
	}
	if got := await(t, b, "in", "done", "文字"); got.Text != "需要手动接收" {
		t.Fatal(got)
	}
	src := filepath.Join(t.TempDir(), "field.pcapng")
	raw := bytes.Repeat([]byte{0, 1, 2, 0xff}, 350000)
	if err := os.WriteFile(src, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Send(target, "field.pcapng", src, "", false); err != nil {
		t.Fatal(err)
	}
	item := await(t, b, "in", "done", "field.pcapng")
	await(t, a, "out", "done", "field.pcapng")
	path, e := b.Received(item.ID)
	if e != nil {
		t.Fatal(e)
	}
	got, e := os.ReadFile(path)
	if e != nil || !bytes.Equal(got, raw) || item.Bytes != int64(len(raw)) {
		t.Fatal(e, item)
	}
	b.Auto(false)
	_, e = a.Send(target, "bad.pcapng", src, "", false)
	if e != nil {
		t.Fatal(e)
	}
	req = await(t, b, "in", "pending", "bad.pcapng")
	b.Decide(req.ID, false)
	await(t, a, "out", "failed", "bad.pcapng")
	if _, e = b.Received(req.ID); e == nil {
		t.Fatal("rejected file exposed")
	}
	id, e := a.Send(target, "stop.pcapng", src, "", false)
	if e != nil {
		t.Fatal(e)
	}
	await(t, b, "in", "pending", "stop.pcapng")
	a.Cancel(id)
	await(t, a, "out", "cancelled", "stop.pcapng")
	await(t, b, "in", "failed", "stop.pcapng")
	b.Stop()
	if _, e = a.Connect(target); e == nil {
		t.Fatal("listener remained reachable")
	}
}
func TestChecksumAndBounds(t *testing.T) {
	s := launch(t, "android")
	src := []byte("original")
	expected := sha256.Sum256(src)
	s.mu.Lock()
	v, e := s.newLocked(Item{Direction: "in", Name: "ok.xml", Size: 8, Kind: "file", Status: "transferring"})
	s.mu.Unlock()
	if e != nil {
		t.Fatal(e)
	}
	v.digest = hex.EncodeToString(expected[:])
	dir := filepath.Join(s.dir, "inbox", v.ID)
	if e = s.receive(bytes.NewReader([]byte("changed!")), v, dir); e == nil {
		t.Fatal("bad hash accepted")
	}
	if _, e = os.Stat(dir); !os.IsNotExist(e) {
		t.Fatal("temporary bytes remained")
	}
	for _, name := range []string{"../escape", "C:tmp", "con.xml", "file/part", "test\x00"} {
		if validName(name) {
			t.Fatal(name)
		}
	}
	for _, a := range []string{"http://1.1.1.1:80", "privatehost:80", "127.0.0.1:80/?x", "127.0.0.1:0"} {
		if _, e := endpoint(a); e == nil {
			t.Fatal(a)
		}
	}
}
func TestExpiredDialExplainsIsolation(t *testing.T) {
	c := client()
	c.Transport = &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, &net.DNSError{IsTimeout: true} }}
	_, e := verify(context.Background(), c, "http://192.168.1.1:321/api/p2p/")
	if e == nil || !strings.Contains(e.Error(), "客户端隔离") || !strings.Contains(e.Error(), "同一交换机") {
		t.Fatal(e)
	}
}
func TestBeaconRequiresProtocolAndSourceAddress(t *testing.T) {
	s := launch(t, "windows")
	p := s.View().Self
	p.Address = "8.8.8.8:123"
	raw, _ := json.Marshal(p)
	src := netip.MustParseAddr("192.168.1.3")
	got, ok := validBeacon(raw, src, "different")
	if !ok || !strings.HasPrefix(got.Address, "192.168.1.3:") {
		t.Fatal(got)
	}
	if _, ok = validBeacon(raw, src, p.ID); ok {
		t.Fatal("own beacon")
	}
	if _, ok = validBeacon(raw, netip.MustParseAddr("8.8.8.8"), ""); ok {
		t.Fatal("public beacon")
	}
}
func TestNoUploadWithoutGrant(t *testing.T) {
	s := launch(t, "windows")
	r := httptest.NewRequest("POST", rootPath+"upload", strings.NewReader("x"))
	r.RemoteAddr = "192.168.1.7:6450"
	r.Header.Set("X-NetPulse-Drop", protocol)
	w := httptest.NewRecorder()
	s.handle(w, r)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
}

type endless struct{}

func (endless) Read([]byte) (int, error) { return 0, errors.New("unexpected read") }
func TestCancelledSourceDoesNotRead(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	_, e := io.Copy(io.Discard, contextual{ctx, endless{}})
	if !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestNoticesOnlyExposeIncomingOfferMetadata(t *testing.T) {
	s := launch(t, "windows")
	s.mu.Lock()
	for _, item := range []Item{
		{Direction: "in", Status: "pending", Kind: "file", Name: "sensitive.xml", Peer: "phone", Size: 300},
		{Direction: "in", Status: "done", Kind: "text", Text: "secret-body", Size: 11},
		{Direction: "out", Status: "pending", Kind: "file"}, {Direction: "in", Status: "done", Kind: "file"},
	} {
		_, e := s.newLocked(item)
		if e != nil {
			s.mu.Unlock()
			t.Fatal(e)
		}
	}
	s.mu.Unlock()
	notices := s.Notices()
	b, _ := json.Marshal(notices)
	if len(notices) != 2 || bytes.Contains(b, []byte("secret-body")) || bytes.Contains(b, []byte("sensitive.xml")) || !bytes.Contains(b, []byte("phone")) {
		t.Fatalf("unexpected notice metadata: %s", b)
	}
	s.Stop()
	if len(s.Notices()) != 0 {
		t.Fatal("stopped listener still showing cards")
	}
}

func TestInterruptedFileTracksBytesAndCleanup(t *testing.T) {
	s := new(Service)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	row := &transfer{Item: Item{Kind: "file", Direction: "in", Status: "transferring", Size: 10}, ctx: ctx, cancel: cancel, started: time.Now()}
	dir := filepath.Join(t.TempDir(), "transfer")
	body := io.MultiReader(strings.NewReader("123"), iotest.ErrReader(io.ErrUnexpectedEOF))
	err := s.receive(body, row, dir)
	s.finish(row, err)
	if row.Bytes != 3 || row.Size != 10 || row.Status != "failed" || row.Detail != "传输连接提前关闭" || row.PartialFile != "removed" {
		t.Fatalf("interrupted receiver: %+v", row.Item)
	}
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("inbox entry remains: %v", err)
	}
}

func TestPartialFileCleanupFailureAndEarlyFailure(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got := removePartial(dir); got != "cleanupFailed" {
		t.Fatalf("false cleanup success: %s", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	row := &transfer{Item: Item{Kind: "file"}, ctx: ctx, cancel: cancel}
	if err := new(Service).receive(strings.NewReader(""), row, filepath.Join(blocker, "not-a-directory")); err == nil || row.PartialFile != "" {
		t.Fatalf("unexpected pre-upload disposition: %q, %v", row.PartialFile, err)
	}
}

func TestSenderDisconnectDoesNotClaimReceiverCleanup(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	row := &transfer{Item: Item{Direction: "out", Status: "transferring", Bytes: 8, Size: 16}, ctx: ctx, cancel: cancel}
	new(Service).finish(row, &net.OpError{Op: "write", Net: "tcp", Err: net.ErrClosed})
	if row.Status != "failed" || row.PartialFile != "" || row.Detail != "传输连接中断，请检查两端网络" {
		t.Fatal(row.Item)
	}
}
