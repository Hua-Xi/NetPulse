package site

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func desktopMap(t *testing.T) (*Store, Package) {
	t.Helper()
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
	return s, p
}
func picture(t *testing.T, format string) string {
	t.Helper()
	var b bytes.Buffer
	im := image.NewRGBA(image.Rect(0, 0, 20, 16))
	var e error
	if format == "png" {
		e = png.Encode(&b, im)
	} else {
		e = jpeg.Encode(&b, im, nil)
	}
	if e != nil {
		t.Fatal(e)
	}
	return "data:image/" + format + ";base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}
func TestMapFromDesktopAndBack(t *testing.T) {
	s, original := desktopMap(t)
	v, e := s.ReadMap()
	if e != nil || v.Revision == "" || !reflect.DeepEqual(v.Map, original.Map) || v.Map.Pins[0].Y != .3 || v.Map.CAD.Hidden[0] != "一层" {
		t.Fatal(e, v)
	}
	rev := v.Revision
	v.Map.Pins[0].Label = "机房"
	v.Map.Pins[0].X = .75
	v.Map.CAD.Hidden = []string{}
	saved, e := s.SaveMap(MapUpdate{rev, &v.Map})
	if e != nil || saved.Revision == rev {
		t.Fatal(e)
	}
	check := func(m Map) {
		t.Helper()
		out, e := Decode(bytes.NewReader(s.Export()))
		if e != nil {
			t.Fatal(e)
		}
		if !reflect.DeepEqual(out.Map, m) {
			t.Fatal("地图导出字段或坐标变化")
		}
		// A mobile map edit must leave every unrelated desktop field untouched.
		out.Map = original.Map
		out.Project.UpdatedAt = original.Project.UpdatedAt
		if !reflect.DeepEqual(out, original) {
			t.Fatal("手机编辑修改了其他桌面字段")
		}
		again, e := Open(s.Directory())
		if e != nil {
			t.Fatal(e)
		}
		v, e := again.ReadMap()
		if e != nil || !reflect.DeepEqual(v.Map, m) {
			t.Fatal("重开丢失地图", e)
		}
		if _, e = again.SaveMap(MapUpdate{saved.Revision, &m}); !errors.Is(e, ErrMapConflict) {
			t.Fatal("重启后接受旧客户端写入")
		}
	}
	check(saved.Map)
	for _, format := range []string{"jpeg", "png"} {
		m := Map{Photo: picture(t, format), Pins: []Pin{{IP: "192.0.2.1", Label: "机柜", X: 1, Y: 0}}}
		saved, e = s.SaveMap(MapUpdate{saved.Revision, &m})
		if e != nil {
			t.Fatal(e)
		}
		check(m)
	}
	clear := Map{Pins: []Pin{}}
	saved, e = s.SaveMap(MapUpdate{saved.Revision, &clear})
	if e != nil || saved.Map.Photo != "" || saved.Map.CAD != nil || len(saved.Map.Pins) != 0 {
		t.Fatal(e)
	}
	check(clear)
}
func TestMapConflictAndObservationRefresh(t *testing.T) {
	s, p := desktopMap(t)
	initial := s.MapStatus()
	// An ordinary project edit and observations must not invalidate a map draft.
	if e := s.Reserve(Reservation{"192.0.2.22", "机房", true}); e != nil {
		t.Fatal(e)
	}
	_, gen := s.Snapshot()
	if e := s.Observe(gen, []Device{{IP: "192.0.2.1", State: "down"}}); e != nil {
		t.Fatal(e)
	}
	st := s.MapStatus()
	if initial.Revision != st.Revision {
		t.Fatal("unrelated update invalidated map")
	}
	states := map[string]string{}
	for _, d := range st.Devices {
		states[d.IP] = d.State
	}
	if states["192.0.2.1"] != "offline" || states["127.0.0.1"] != "unknown" {
		t.Fatal(states)
	}
	// Two independent editors save from the same base, exactly one may win.
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			m := Map{Photo: picture(t, "png"), Pins: []Pin{{IP: "192.0.2.1", X: float64(i), Y: .5}}}
			_, e := s.SaveMap(MapUpdate{st.Revision, &m})
			errs <- e
		}(i)
	}
	wg.Wait()
	close(errs)
	wins, conflicts := 0, 0
	for e := range errs {
		if e == nil {
			wins++
		} else if errors.Is(e, ErrMapConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if wins != 1 || conflicts != 1 {
		t.Fatal(wins, conflicts)
	}
	// Even importing the same package is a different editing session.
	before := s.MapStatus()
	if e := s.Import(p); e != nil {
		t.Fatal(e)
	}
	if _, e := s.SaveMap(MapUpdate{before.Revision, &p.Map}); !errors.Is(e, ErrMapConflict) {
		t.Fatal("导入后接受旧地图", e)
	}
}
func TestMapValidationIsAtomic(t *testing.T) {
	s, _ := desktopMap(t)
	start := s.Export()
	v, _ := s.ReadMap()
	m := v.Map
	m.Pins = []Pin{{IP: "192.0.2.1", X: 1.2, Y: 0}}
	if _, e := s.SaveMap(MapUpdate{v.Revision, &m}); e == nil {
		t.Fatal("越界标点通过")
	}
	m = Map{Photo: "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("not-png"))}
	if _, e := s.SaveMap(MapUpdate{v.Revision, &m}); e == nil {
		t.Fatal("无效底图通过")
	}
	m = v.Map
	m.Photo = picture(t, "png")
	if _, e := s.SaveMap(MapUpdate{v.Revision, &m}); e == nil {
		t.Fatal("双底图通过")
	}
	m = v.Map
	m.Pins = []Pin{{IP: "192.0.2.1", Label: "password=example", X: .5, Y: .5}}
	if _, e := s.SaveMap(MapUpdate{v.Revision, &m}); e == nil {
		t.Fatal("凭据标签被保存")
	}
	if _, e := s.SaveMap(MapUpdate{v.Revision, nil}); e == nil {
		t.Fatal("空指针丢弃地图")
	}
	if !bytes.Equal(s.Export(), start) || s.MapStatus().Revision != v.Revision {
		t.Fatal("失败写入修改原始交接包")
	}
	for _, q := range []string{`{"map":{}}`, `{"revision":"x","map":null}`, `{"revision":"x","map":{"url":"https://x"}}`, `{"revision":"x","map":{}} {}`} {
		if _, e := DecodeMapUpdate(strings.NewReader(q)); e == nil {
			t.Fatal(q)
		}
	}
	q, e := DecodeMapUpdate(strings.NewReader(`{"revision":"rev","map":{"photo":"","pins":[]}}`))
	if e != nil || q.Revision != "rev" || q.Map == nil {
		t.Fatal(q, e)
	}
}
func TestStatusHonorsLatestAndOmitsPhoto(t *testing.T) {
	s, p := desktopMap(t)
	p.Map = Map{Photo: picture(t, "png"), Pins: p.Map.Pins}
	p.Health.Time = "2026-11-29T11:00:00+08:00"
	p.Health.Latency = []Reading{{IP: "192.0.2.1", Status: "offline"}}
	if e := s.Import(p); e != nil {
		t.Fatal(e)
	}
	status := s.MapStatus()
	data, e := json.Marshal(status)
	if e != nil || bytes.Contains(data, []byte("base64")) || bytes.Contains(data, []byte(`"map"`)) {
		t.Fatal(string(data), e)
	}
	for _, d := range status.Devices {
		if d.IP == "192.0.2.1" && (d.State != "offline" || d.Label != "样例网关" || d.Seen != p.Health.Time) {
			t.Fatal(d)
		}
	}
}

func TestProbeSavedPinsAndIgnoreStaleResults(t *testing.T) {
	s, p := desktopMap(t)
	m := p.Map
	m.Pins = []Pin{{IP: "10.0.0.1", X: .1, Y: .2}, {IP: "10.0.0.2", X: .3, Y: .4}, {IP: "10.0.0.3", X: .5, Y: .6}}
	saved, e := s.SaveMap(MapUpdate{s.MapStatus().Revision, &m})
	if e != nil {
		t.Fatal(e)
	}
	before := s.Export()
	state := func(ctx context.Context, ip string) (string, error) {
		switch ip {
		case "10.0.0.1":
			return "online", nil
		case "10.0.0.2":
			return "offline", nil
		case "10.0.0.3":
			return "", errors.New("probe permission denied")
		default:
			t.Errorf("unsaved target %s", ip)
			return "", errors.New("unexpected target")
		}
	}
	got, e := s.ProbePins(context.Background(), saved.Revision, state)
	if e != nil {
		t.Fatal(e)
	}
	want := map[string]string{"10.0.0.1": "online", "10.0.0.2": "offline", "10.0.0.3": "unknown"}
	for _, d := range got.Devices {
		if w, ok := want[d.IP]; ok {
			if w != d.State || d.Seen == "" {
				t.Fatal(d, w)
			}
			delete(want, d.IP)
		}
	}
	if len(want) > 0 {
		t.Fatal(want)
	}
	if !reflect.DeepEqual(s.MapStatus(), got) || !bytes.Equal(before, s.Export()) {
		t.Fatal("实时状态被轮询覆盖或写入了交接包")
	}
	// Importing the same package while workers run discards all old outcomes.
	started := make(chan struct{})
	proceed := make(chan struct{})
	done := make(chan error, 1)
	var once sync.Once
	go func() {
		_, e := s.ProbePins(context.Background(), saved.Revision, func(context.Context, string) (string, error) {
			once.Do(func() { close(started) })
			<-proceed
			return "online", nil
		})
		done <- e
	}()
	<-started
	if _, e = s.ProbePins(context.Background(), saved.Revision, state); e == nil {
		t.Error("overlapping probe accepted")
	}
	fresh, _ := s.Snapshot()
	if e = s.Import(fresh); e != nil {
		t.Fatal(e)
	}
	close(proceed)
	if e = <-done; !errors.Is(e, ErrMapConflict) {
		t.Fatal("old probe committed", e)
	}
	for _, d := range s.MapStatus().Devices {
		if strings.HasPrefix(d.IP, "10.") && d.State != "unknown" {
			t.Fatal("old observations crossed import", d)
		}
	}
}
