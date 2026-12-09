package main

import (
	"bytes"
	"context"
	"encoding/json"
	"netpulse/internal/baseline"
	"netpulse/internal/storage"
	"os"
	"path/filepath"
	"testing"
)

func TestReadOnlyReleaseCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NETPULSE_HOME", dir)
	call := func(args ...string) (string, error) {
		var out, errout bytes.Buffer
		e := run(args, &out, &errout)
		return out.String(), e
	}
	path := filepath.Join(dir, "history.db")
	if s, e := call("baseline"); e != nil || !json.Valid([]byte(s)) {
		t.Fatal(s, e)
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("empty query wrote database")
	}
	if s, e := call("toolbox", "cidr", "10.0.0.5/24"); e != nil || !json.Valid([]byte(s)) {
		t.Fatal(s, e)
	}
	for _, args := range [][]string{{"toolbox", "cidr", "10.0.0.5/24", "-bits", "0"}, {"toolbox", "wol", "001122334455"}, {"toolbox", "mac", "x"}, {"toolbox", "cidr", "10.0.0.0/8", "-bits", "24"}, {"baseline", "-save"}} {
		if _, e := call(args...); e == nil {
			t.Fatal("accepted", args)
		}
	}
	db, e := storage.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	snap := baseline.Snapshot{Time: "fixture", Facts: map[string]string{"设备": "相机"}}
	if e = db.PutDocument(context.Background(), "health", "current", snap); e != nil {
		t.Fatal(e)
	}
	db.Close()
	out, e := call("baseline")
	if e != nil {
		t.Fatal(e)
	}
	var v baseline.Snapshot
	if e = json.Unmarshal([]byte(out), &v); e != nil || v.Time != "fixture" {
		t.Fatal(out, e)
	}
}
