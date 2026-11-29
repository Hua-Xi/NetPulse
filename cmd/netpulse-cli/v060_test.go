package main

import (
	"bytes"
	"encoding/json"
	"io"
	"testing"
)

func TestOpticalCLIAndReadonlyHeal(t *testing.T) {
	var out bytes.Buffer
	if err := field060("fiber", []string{"calc", "-spec", "1g-sm-10", "-rx", "-12", "-tx", "-3"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	var v struct {
		Grade  string
		LossDB float64
	}
	if err := json.Unmarshal(out.Bytes(), &v); err != nil || v.Grade != "healthy" || v.LossDB != 9 {
		t.Fatal(out.String(), err)
	}
	for _, v := range [][]string{{"heal", "apply"}, {"heal", "check", "-interface", "-1"}, {"fiber", "calc", "-spec", "1g-sm-10"}, {"fiber", "otdr", "-file", "missing.sor"}} {
		if err := field060(v[0], v[1:], io.Discard, io.Discard); err == nil {
			t.Fatal(v)
		}
	}
}
