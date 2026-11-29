package selfcheck

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestScriptAndStrictImport(t *testing.T) {
	if !bytes.HasPrefix(Script, []byte{239, 187, 191}) || !bytes.Contains(Script, []byte("8500-")) {
		t.Fatal("embedded script")
	}
	r := Report{"netpulse.selfcheck/1", "2026-11-29T02:00:00Z", 1, -1, "off", 8, 1, Probe{"ok", 1}, Probe{"fail", -1}, Probe{"unknown", -1}}
	b, _ := json.Marshal(r)
	v, e := Parse(b)
	if e != nil || v.Brief() == "" {
		t.Fatal(e)
	}
	for _, bad := range [][]byte{[]byte("{}"), append(append([]byte{}, b...), b...), bytes.Replace(b, []byte(`"off"`), []byte(`"password"`), 1), bytes.Replace(b, []byte(`"routes":8`), []byte(`"token":"secret"`), 1), make([]byte, Limit+1)} {
		if _, e := Parse(bad); e == nil {
			t.Fatal("accepted malformed report")
		}
	}
}
