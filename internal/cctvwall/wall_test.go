package cctvwall

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/cctvprov"
	"strings"
	"testing"
	"time"
)

func TestSnapshotProtocols(t *testing.T) {
	for _, v := range []string{"onvif", "hikvision", "dahua"} {
		t.Run(v, func(t *testing.T) {
			var b bytes.Buffer
			jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 32, 24)), nil)
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					action := r.Header.Get("Content-Type")
					switch {
					case strings.Contains(action, "GetCapabilities"):
						fmt.Fprintf(w, "<GetCapabilitiesResponse><Media><XAddr>http://%s/media</XAddr></Media></GetCapabilitiesResponse>", r.Host)
					case strings.Contains(action, "GetProfiles"):
						fmt.Fprint(w, `<GetProfilesResponse><Profiles token="p1"/></GetProfilesResponse>`)
					case strings.Contains(action, "GetSnapshotUri"):
						fmt.Fprintf(w, "<GetSnapshotUriResponse><MediaUri><Uri>http://%s/img</Uri></MediaUri></GetSnapshotUriResponse>", r.Host)
					default:
						t.Error(action)
					}
					return
				}
				if r.Header.Get("Authorization") == "" {
					w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
					w.WriteHeader(401)
					return
				}
				w.Write(b.Bytes())
			}))
			defer s.Close()
			got, e := Snapshot(context.Background(), cctvprov.Device{IP: "127.0.0.1", Vendor: v, BaseURL: s.URL}, cctvprov.Credentials{User: "user", Password: "mock"})
			if e != nil || !bytes.Equal(got, b.Bytes()) {
				t.Fatal(e)
			}
		})
	}
}
func TestRTSPWallAndTicket(t *testing.T) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	release := make(chan struct{})
	done := make(chan error, 1)
	defer func() {
		close(release)
		select {
		case e := <-done:
			if e != nil {
				t.Error(e)
			}
		case <-time.After(2 * time.Second):
			t.Error("RTSP mock still running")
		}
	}()
	go func() {
		done <- func() error {
			cn, e := ln.Accept()
			if e != nil {
				return e
			}
			defer cn.Close()
			cn.SetDeadline(time.Now().Add(4 * time.Second))
			r := bufio.NewReader(cn)
			for _, op := range []string{"DESCRIBE", "SETUP", "PLAY"} {
				line, e := r.ReadString('\n')
				if e != nil || !strings.HasPrefix(line, op+" ") {
					return fmt.Errorf("method %s: %v", op, e)
				}
				seq := ""
				for {
					l, e := r.ReadString('\n')
					if e != nil {
						return e
					}
					if strings.HasPrefix(l, "CSeq:") {
						seq = strings.TrimSpace(strings.TrimPrefix(l, "CSeq:"))
					}
					if l == "\r\n" {
						break
					}
				}
				body := ""
				extra := ""
				switch op {
				case "DESCRIBE":
					body = "m=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=fmtp:96 sprop-parameter-sets=Z0IAHw==,aM4G4g==\r\na=control:track1\r\n"
				case "SETUP":
					extra = "Session: 321;timeout=90\r\nTransport: RTP/AVP/TCP;unicast;interleaved=0-1\r\n"
				}
				fmt.Fprintf(cn, "RTSP/1.0 200 OK\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s", seq, extra, len(body), body)
			}
			pkt := []byte{0x80, 0xe0, 0, 1, 0, 0, 3, 0, 0, 0, 0, 1, 0x65, 1, 2, 3}
			cn.Write(append([]byte{'$', 0, 0, byte(len(pkt))}, pkt...))
			<-release
			return nil
		}()
	}()
	d := cctvprov.Device{IP: "127.0.0.1", SubRTSP: "rtsp://" + ln.Addr().String() + "/sub"}
	s, e := Open(context.Background(), d, cctvprov.Credentials{}, false)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	deny, e := http.Get(s.URL + "x")
	if e != nil {
		t.Fatal(e)
	}
	deny.Body.Close()
	if deny.StatusCode != 404 {
		t.Fatal("wrong token accepted")
	}
	res, e := http.Get(s.URL)
	if e != nil {
		t.Fatal(e)
	}
	defer res.Body.Close()
	var f frame
	line, _ := bufio.NewReader(res.Body).ReadBytes(10)
	t.Log(string(line))
	if e := json.Unmarshal(line, &f); e != nil || !f.Key || f.Codec != "avc1.42001F" || len(f.Data) < 12 {
		t.Fatal(f, e)
	}
	deny, e = http.Get(s.URL)
	if e != nil {
		t.Fatal(e)
	}
	deny.Body.Close()
	if deny.StatusCode != 404 {
		t.Fatal("replay accepted")
	}
}
func TestFragmentLossAndCodec(t *testing.T) {
	if _, e := video("m=video 0 RTP/AVP 99\na=rtpmap:99 H265/90000"); e == nil {
		t.Fatal("unsupported codec")
	}
	a := assembler{codec: "H264", sps: []byte{0x67, 0x42, 0, 0x1f}}
	pkt := func(seq uint16, ts uint32, marker byte, data ...byte) []byte {
		p := make([]byte, 12)
		p[0] = 128
		p[1] = marker | 96
		binary.BigEndian.PutUint16(p[2:], seq)
		binary.BigEndian.PutUint32(p[4:], ts)
		return append(p, data...)
	}
	a.packet(pkt(1, 100, 0, 0x7c, 0x85, 0x11))
	if _, ok := a.packet(pkt(3, 100, 128, 0x7c, 0x45, 0x22)); ok || a.dropped != 1 {
		t.Fatal("damaged frame accepted")
	}
	f, ok := a.packet(pkt(4, 3100, 128, 0x65, 0x33))
	if !ok || !f.Key || f.Dropped != 1 {
		t.Fatal("recovery", f)
	}
	// Build a real JPEG entropy scan plus its quantizers and verify RFC 2435 reconstruction.
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil)
	src := b.Bytes()
	var q, entropy []byte
	for i := 2; i+4 < len(src); {
		sz := int(binary.BigEndian.Uint16(src[i+2:]))
		next := i + 2 + sz
		if src[i+1] == 0xdb {
			for k := i + 4; k+65 <= next; k += 65 {
				q = append(q, src[k+1:k+65]...)
			}
		}
		if src[i+1] == 0xda {
			entropy = src[next : len(src)-2]
			break
		}
		i = next
	}
	body := append([]byte{0, 0, 0, 0, 1, 128, 2, 2, 0, 0, 0, byte(len(q))}, q...)
	j := assembler{codec: "JPEG"}
	f, ok = j.packet(pkt(4, 100, 128, append(body, entropy...)...))
	if !ok {
		t.Fatal("JPEG discarded")
	}
	if _, e := jpeg.Decode(bytes.NewReader(f.Data)); e != nil {
		t.Fatal(e)
	}
}

var _ = io.EOF

func TestVendorSnapshotFallback(t *testing.T) {
	var frame bytes.Buffer
	if err := jpeg.Encode(&frame, image.NewRGBA(image.Rect(0, 0, 32, 24)), nil); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		vendor string
		paths  []string
	}{
		{"hikvision", []string{"/onvif/device_service", "/ISAPI/Streaming/channels/101/picture", "/ISAPI/Streaming/channels/1/picture"}},
		{"dahua", []string{"/onvif/device_service", "/cgi-bin/snapshot.cgi"}},
	} {
		t.Run(tc.vendor, func(t *testing.T) {
			requests := make(chan string, 8)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests <- r.URL.Path
				if r.URL.Path != tc.paths[len(tc.paths)-1] {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", "image/jpeg")
				w.Write(frame.Bytes())
			}))
			defer server.Close()
			dev := cctvprov.Device{IP: "127.0.0.1", BaseURL: server.URL, Vendor: tc.vendor}
			got, err := Snapshot(context.Background(), dev, cctvprov.Credentials{})
			if err != nil || !bytes.Equal(got, frame.Bytes()) {
				t.Fatal("vendor snapshot fallback failed", err)
			}
			for _, want := range tc.paths {
				select {
				case got := <-requests:
					if got != want {
						t.Fatalf("requested %q, want %q", got, want)
					}
				default:
					t.Fatalf("missing request to %s", want)
				}
			}
			if len(requests) != 0 {
				t.Fatal("unexpected snapshot follow-up request")
			}
		})
	}
}
