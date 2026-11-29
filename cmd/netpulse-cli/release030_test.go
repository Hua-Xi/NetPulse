package main

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func TestReleaseCLIResultFields(t *testing.T) {
	t.Setenv("NETPULSE_HOME", t.TempDir())
	for _, args := range [][]string{{"toolbox", "mac", "74:39:89:22:9d:44"}, {"env"}} {
		var out bytes.Buffer
		if e := run(args, &out, io.Discard); e != nil {
			t.Fatal(e)
		}
		var obj map[string]json.RawMessage
		if e := json.Unmarshal(out.Bytes(), &obj); e != nil {
			t.Fatal(e)
		}
		if args[0] == "env" {
			for _, k := range []string{"wifi", "proxy"} {
				if _, ok := obj[k]; !ok {
					t.Fatal("missing", k)
				}
			}
		} else if string(obj["vendor"]) != `"TP-LINK TECHNOLOGIES CO.,LTD."` {
			t.Fatal(string(obj["vendor"]))
		}
	}
}
