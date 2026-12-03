package cctvwall

import (
	"bytes"
	"context"
	"encoding/hex"
	"github.com/bluenviron/mediacommon/pkg/formats/fmp4"
	"image"
	"image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvguard"
	"strings"
	"testing"
	"time"
)

func TestFragmentedH264(t *testing.T) {
	decode := func(s string) []byte {
		p, e := hex.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	m := mux{sps: decode("67640028acd940780227e584000003000400000300f03c60c658"), pps: decode("68ee3c80")}
	var frames []packet
	for i, s := range []string{"6588840033ff", "419a216c45ff", "419a423c2193"} {
		e := m.push([][]byte{decode(s)}, int64(30000+i*3000), func(p packet) { frames = append(frames, p) })
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(frames) != 2 || !frames[0].key || frames[1].key || !bytes.Contains(frames[0].init, []byte("moov")) || frames[0].codec != "avc1.640028" {
		t.Fatal("missing AVC configuration")
	}
	for _, f := range frames {
		var p fmp4.Parts
		if e := p.Unmarshal(f.data); e != nil || len(p) != 1 || p[0].Tracks[0].Samples[0].Duration < 2999 {
			t.Fatal(e)
		}
	}
}
func TestMJPEGSubscriberDisconnect(t *testing.T) {
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 18)), nil)
	p, e := jpegPacket(b.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	m := Manager{state: State{Active: true, ID: "selected", Mode: "MJPEG"}, session: &stream{}}
	bad := httptest.NewRecorder()
	m.Media(bad, httptest.NewRequest("GET", "/", nil), "another")
	if bad.Code != 404 {
		t.Fatal(bad.Code)
	}
	srv := httptest.NewServer(httpHandler(&m))
	defer srv.Close()
	done := make(chan error, 1)
	go func() {
		res, e := srv.Client().Get(srv.URL)
		if e != nil {
			done <- e
			return
		}
		defer res.Body.Close()
		_, params, e := mime.ParseMediaType(res.Header.Get("Content-Type"))
		if e != nil {
			done <- e
			return
		}
		r := multipart.NewReader(res.Body, params["boundary"])
		part, e := r.NextPart()
		if e == nil {
			var got []byte
			got, e = io.ReadAll(part)
			if !bytes.Equal(got, p.data) {
				e = io.ErrUnexpectedEOF
			}
		}
		done <- e
	}()
	deadline := time.After(3 * time.Second)
	for {
		m.mu.Lock()
		ch := m.viewer
		m.mu.Unlock()
		if ch != nil {
			ch <- p
			ch <- p
			break
		}
		select {
		case <-deadline:
			t.Fatal("no subscriber")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if !m.Status().Active {
		t.Fatal("viewer stopped producer")
	}
}
func httpHandler(m *Manager) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { m.Media(w, r, "selected") }
}
func TestIdleAndStop(t *testing.T) {
	// Hold the per-camera gate; the worker must cancel the blocked acquire without a network request.
	release, err := cctvguard.Acquire(context.Background(), "10.255.255.254")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	m := Manager{idle: time.Millisecond}
	s, e := m.Start(cctv.Device{URL: "http://10.255.255.254", Vendor: "hikvision"}, false, false)
	if e != nil || s.ID == "" {
		t.Fatal(e)
	}
	limit := time.After(3 * time.Second)
	for m.Status().Active {
		select {
		case <-limit:
			t.Fatal("idle worker stuck")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	m.Stop()
	if !strings.Contains(m.Status().Error, "无操作") {
		t.Fatal(m.Status())
	}
}
