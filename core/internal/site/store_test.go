package site

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestDesktopRoundTrip(t *testing.T) {
	b, e := os.ReadFile("testdata/desktop.netpulse.json")
	if e != nil {
		t.Fatal(e)
	}
	p, e := Decode(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Import(p); e != nil {
		t.Fatal(e)
	}
	var want, got map[string]any
	if json.Unmarshal(b, &want) != nil || json.Unmarshal(s.Export(), &got) != nil || !reflect.DeepEqual(want, got) {
		t.Fatal("现场包往返字段有差异")
	}
}
func TestAtomicUpdatesAndReopen(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for i := 1; i <= 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if e := s.Reserve(Reservation{fmt.Sprintf("192.0.2.%d", i), "机柜", true}); e != nil {
				t.Error(e)
			}
		}(i)
	}
	wg.Wait()
	p, gen := s.Snapshot()
	if len(p.Reservations) != 16 {
		t.Fatal(len(p.Reservations))
	}
	if e = s.Import(p); e != nil {
		t.Fatal(e)
	}
	if e = s.Observe(gen, []Device{{IP: "192.0.2.99"}}); e == nil {
		t.Fatal("stale scan accepted")
	}
	saved := s.Export()
	if e = s.Reserve(Reservation{"192.0.2.20", "password=example", true}); e == nil {
		t.Fatal("secret accepted")
	}
	if !bytes.Equal(saved, s.Export()) {
		t.Fatal("failed save changed project")
	}
	reopened, e := Open(dir)
	if e != nil || !bytes.Equal(saved, reopened.Export()) {
		t.Fatal(e)
	}
	entries, _ := filepath.Glob(filepath.Join(dir, ".site-*"))
	if len(entries) > 0 {
		t.Fatal(entries)
	}
}
func TestMatrixThresholdAndLimits(t *testing.T) {
	var p Package
	for i := 1; i <= 215; i++ {
		p.Reservations = append(p.Reservations, Reservation{fmt.Sprintf("192.0.2.%d", i), "", true})
	}
	check := func(used int, warning bool) {
		t.Helper()
		m, e := p.IPAM("192.0.2.55/24")
		if e != nil || m.Used != used || m.Warning != warning || len(m.Cells) != 254 || m.Cells[0].IP != "192.0.2.1" || m.Cells[253].IP != "192.0.2.254" {
			t.Fatal(m.Used, m.Warning, e)
		}
	}
	check(215, false)
	p.Assets = []Asset{{Device: Device{IP: "192.0.2.216"}}}
	check(216, true)
	for _, b := range []string{`{"schema":"other"}`, `{} {}`, strings.Repeat(" ", Limit+1), `{"assets":[` + strings.Repeat("null,", 65536) + "null]}"} {
		if _, e := Decode(strings.NewReader(b)); e == nil {
			t.Fatal("accepted invalid package")
		}
	}
}
func TestStripDynamicSecrets(t *testing.T) {
	p, e := Decode(strings.NewReader(`{"schema":"netpulse.site/1","project":{"name":"A"},"vault":{"a":"hidden"},"health":{"facts":{"Api-Key":"hidden","gateway":"test"}}}`))
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Health.Facts) != 1 {
		t.Fatal(p.Health)
	}
}
