// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestCaptureReattachAndSaveOriginal(t *testing.T) {
	s := new(Server)
	defer s.captureFile.close()
	gate := make(chan struct{})
	ready := make(chan struct{})
	root := t.TempDir()
	header := make([]byte, 48)
	le := binary.LittleEndian
	le.PutUint32(header, 0x0a0d0d0a)
	le.PutUint32(header[28:], 1)
	packet := make([]byte, 104)
	le.PutUint32(packet, 6)
	le.PutUint32(packet[4:], 104)
	le.PutUint32(packet[20:], 72)
	le.PutUint32(packet[24:], 72)
	le.PutUint32(packet[100:], 104)
	eth := packet[28:100]
	eth[12] = 8
	eth[14] = 0x45
	eth[23] = 6
	copy(eth[26:30], []byte{192, 0, 2, 1})
	copy(eth[30:34], []byte{192, 0, 2, 4})
	copy(eth[35:], []byte("payload-should-stay-in-private-pcap"))
	var raw bytes.Buffer
	state, err := s.capture.start("eth0", time.Minute, func(ctx context.Context, _ func(any)) (any, error) {
		if e := s.captureFile.begin(root, 1); e != nil {
			return nil, e
		}
		for j := 0; j < 2010; j++ {
			b := packet
			if j == 0 {
				b = header
			}
			if e := s.captureFile.appendBlock(b); e != nil {
				return nil, e
			}
			raw.Write(b)
		}
		close(ready)
		select {
		case <-gate:
		case <-ctx.Done():
		}
		return map[string]int{"frames": 2009}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-ready:
	case <-time.After(4 * time.Second):
		t.Fatal("no preview")
	}
	entries, e := os.ReadDir(root)
	if e != nil || len(entries) != 0 {
		t.Fatal("temporary capture has a public filename")
	}
	get := func(ctx context.Context, query string) taskSnapshot {
		req := httptest.NewRequest(http.MethodGet, "/api/root/capture-status"+query, nil).WithContext(ctx)
		v, e := s.handleRoot(req, "root/capture-status")
		if e != nil {
			t.Fatal(e)
		}
		return v.(taskSnapshot)
	}
	ctx, drop := context.WithCancel(context.Background())
	preview := get(ctx, "")
	drop()
	rows := preview.Result.(captureWindowView)
	if !preview.Running || len(rows.Rows) != 2000 || rows.Rows[0].Number != 10 || rows.Rows[0].Source != "192.0.2.1" || rows.Rows[0].Protocol != "TCP" {
		t.Fatal("invalid preview")
	}
	serialized, _ := json.Marshal(rows)
	if bytes.Contains(serialized, []byte("payload-should")) {
		t.Fatal("payload included in metadata")
	}
	next := get(context.Background(), "?revision=1&after=2008")
	if !next.Running || len(next.Result.(captureWindowView).Rows) != 1 {
		t.Fatal("reconnection lost cursor")
	}
	close(gate)
	s.capture.stop(false)
	req := httptest.NewRequest(http.MethodPost, "/api/root/capture-file", bytes.NewBufferString(`{"revision":1}`))
	file, e := s.handleRoot(req, "root/capture-file")
	if e != nil || !bytes.Equal(file.([]byte), raw.Bytes()) {
		t.Fatal("saved PCAPNG differs", e)
	}
	if _, e = s.captureFile.data(state.Revision + 1); e == nil {
		t.Fatal("stale selection")
	}
}
