package cctv

import (
	"bufio"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"net/textproto"
	"net/url"
	"netpulse/internal/cctvprov"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func packet(n uint16) []byte {
	b := make([]byte, 800)
	b[0] = 128
	b[1] = 128 + 96
	binary.BigEndian.PutUint16(b[2:], n)
	binary.BigEndian.PutUint32(b[4:], uint32(n)*3600)
	b[12] = 0x65
	return b
}

const username = "local-camera-user"
const password = "fixture-camera-private"

func authOK(auth, method, uri string, digest bool) bool {
	if !digest {
		return auth == "Basic "+base64.StdEncoding.EncodeToString([]byte(username+":"+password))
	}
	p := map[string]string{}
	for _, m := range params.FindAllStringSubmatch(auth, -1) {
		p[m[1]] = strings.Trim(m[2], "\"")
	}
	h := func(s string) string { return fmt.Sprintf("%x", md5.Sum([]byte(s))) }
	return strings.HasPrefix(auth, "Digest ") && p["uri"] == uri && p["response"] == h(h(username+":test:"+password)+":abcdef:"+p["nc"]+":"+p["cnonce"]+":auth:"+h(method+":"+uri))
}
func mockCamera(t *testing.T, digest, udp bool) (string, <-chan error) {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { ln.Close() })
	done := make(chan error, 1)
	go func() {
		done <- func() error {
			c, e := ln.Accept()
			if e != nil {
				return e
			}
			defer c.Close()
			c.SetDeadline(time.Now().Add(7 * time.Second))
			reader := textproto.NewReader(bufio.NewReader(c))
			var dest int
			for {
				line, e := reader.ReadLine()
				if e != nil {
					return e
				}
				f := strings.Fields(line)
				if len(f) != 3 {
					return bad
				}
				h, e := reader.ReadMIMEHeader()
				if e != nil {
					return e
				}
				method := f[0]
				if method == "TEARDOWN" {
					return nil
				}
				headers := ""
				body := ""
				status := 200
				if !authOK(h.Get("Authorization"), method, f[1], digest) {
					status = 401
					headers = "WWW-Authenticate: Basic realm=\"test\"\r\n"
					if digest {
						headers = "WWW-Authenticate: Digest realm=\"test\", nonce=\"abcdef\", qop=\"auth\"\r\n"
					}
				} else {
					switch method {
					case "DESCRIBE":
						body = "v=0\r\nm=audio 0 RTP/AVP 0\r\na=control:ignored\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=framesize:96 1920-1080\r\na=control:track1\r\n"
					case "SETUP":
						if !strings.Contains(f[1], "/stream/track1") {
							return bad
						}
						tr := h.Get("Transport")
						if udp && strings.Contains(tr, "TCP") {
							status = 461
						} else {
							headers = "Session: camera;timeout=30\r\nTransport: " + tr + "\r\n"
							if udp {
								i := strings.Index(tr, "client_port=")
								if i < 0 {
									return bad
								}
								fmt.Sscanf(tr[i:], "client_port=%d", &dest)
							}
						}
					case "PLAY":
						if h.Get("Session") != "camera" {
							return bad
						}
					}
				}
				if _, e = fmt.Fprintf(c, "RTSP/1.0 %d response\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s", status, h.Get("CSeq"), headers, len(body), body); e != nil {
					return e
				}
				if method == "PLAY" && status == 200 {
					var u *net.UDPConn
					if udp {
						u, e = net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: dest})
						if e != nil {
							return e
						}
						defer u.Close()
					}
					for _, n := range []uint16{1, 3, 4, 4} {
						p := packet(n)
						if udp {
							_, e = u.Write(p)
						} else {
							_, e = c.Write(append([]byte{'$', 0, byte(len(p) >> 8), byte(len(p))}, p...))
						}
						if e != nil {
							return e
						}
						time.Sleep(10 * time.Millisecond)
					}
				}
			}
		}()
	}()
	return "rtsp://" + ln.Addr().String() + "/stream", done
}
func TestAuthenticatedSamplingAndTransfer(t *testing.T) {
	for _, udp := range []bool{false, true} {
		t.Run(strconv.FormatBool(udp), func(t *testing.T) {
			db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
			if e != nil {
				t.Fatal(e)
			}
			defer db.Close()
			ctx := context.Background()
			target, done := mockCamera(t, udp, udp)
			endpoint, _ := url.Parse(target)
			endpoint.User = url.UserPassword(username, password)
			querySecret := "private-query-value"
			endpoint.RawQuery = "token=" + querySecret
			rows, e := Audit(ctx, db, Request{Targets: []string{endpoint.String()}, Seconds: 1, Remember: true})
			if e != nil || len(rows) != 1 {
				t.Fatal(e)
			}
			r := rows[0]
			if r.Issue != "" || r.Metrics.Missing != 1 || r.Metrics.Packets != 3 || r.Metrics.Loss != 25 || r.Tracks[0].Width != 1920 || r.Metrics.FPS <= 0 || r.Metrics.Keyframes != 3 || udp != (r.Transport == "UDP") {
				t.Fatal(r)
			}
			if e := <-done; e != nil {
				t.Fatal(e)
			}
			raw, _ := json.Marshal(r)
			p, _ := db.Project(ctx, "default")
			b, e := projectio.Export(ctx, db, p)
			if e != nil {
				t.Fatal(e)
			}
			for _, secret := range []string{username, password, querySecret, "vault-cctv"} {
				if bytes.Contains(raw, []byte(secret)) || bytes.Contains(b, []byte(secret)) {
					t.Fatal("credential escaped")
				}
			}
			if e = projectio.CheckVault(ctx, db, []byte(password)); e == nil {
				t.Fatal("pasted password allowed")
			}
			names, e := db.DocumentNames(ctx, "vault-cctv")
			if e != nil || len(names) != 1 {
				t.Fatal("missing encrypted slot", e)
			}
		})
	}
}
func TestRTPWrapAndBounds(t *testing.T) {
	s := newSamples(Track{Codec: "H264", Payload: 96, Clock: 90000})
	now := time.Now()
	for i, n := range []uint16{65534, 0, 65535, 2} {
		s.add(packet(n), now.Add(time.Duration(i)*time.Millisecond))
	}
	s.add([]byte{0}, now)
	p := packet(3)
	p[0] |= 16
	p[14] = 255
	s.add(p, now)
	m := s.finish(time.Second)
	if m.Packets != 4 || m.Missing != 1 || m.Reordered != 1 || m.Gaps != 1 || m.Loss != 20 {
		t.Fatal(m)
	}
	if !isKey([]byte{98, 1, 0x80 | 19}, "H265") || isKey([]byte{98, 1}, "H265") {
		t.Fatal("HEVC FU")
	}
	if len(Rules()) < 12 {
		t.Fatal("rules")
	}
	u, _ := url.Parse("rtsp://127.0.0.1/live")
	if _, e := resolve(u, "rtsp://elsewhere/live"); e == nil {
		t.Fatal("cross-origin credential disclosure")
	}
	if _, e := Audit(context.Background(), nil, Request{Targets: make([]string, 17)}); e == nil {
		t.Fatal("batch limit")
	}
}
func TestCancelBlockedCamera(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		c, e := ln.Accept()
		if e == nil {
			defer c.Close()
			b := make([]byte, 512)
			for {
				if _, e = c.Read(b); e != nil {
					return
				}
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, e = Audit(ctx, nil, Request{Targets: []string{"rtsp://" + ln.Addr().String() + "/"}, Seconds: 10})
	if e == nil {
		t.Fatal("cancel")
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("socket leaked")
	}
}

func TestSDPParameterSets(t *testing.T) {
	for _, tc := range []struct {
		codec, fmtp string
		w, h        int
	}{{"H264", "sprop-parameter-sets=Z0IAH/QCgC3Q", 1280, 720}, {"H265", "sprop-sps=QgEBAAAAAAAAAAAAAAAAoAPAgBDl", 1920, 1080}} {
		s := "m=video 0 RTP/AVP 96\na=fmtp:96 profile=1; " + tc.fmtp + "\na=rtpmap:96 " + tc.codec + "/90000\n"
		ts := tracks(s)
		if len(ts) != 1 || ts[0].Width != tc.w || ts[0].Height != tc.h {
			t.Fatal(ts)
		}
	}
	w, h := dimensions(Track{Codec: "H264"}, "sprop-parameter-sets=Zw==")
	if w != 0 || h != 0 {
		t.Fatal("invalid SPS")
	}
}
func TestRejectedLoginAndBatch(t *testing.T) {
	t.Cleanup(func() { _ = cctvprov.ResetLogin("127.0.0.1", true) })
	target, _ := mockCamera(t, false, false)
	cfg := Request{Targets: []string{target, "rtsp://%xx/invalid"}, User: username, Password: "wrong-test-value", Remember: true, Seconds: 1}
	rows, e := Audit(context.Background(), nil, cfg)
	if e != nil || len(rows) != 2 || !strings.Contains(rows[0].Issue, "401") || len(rows[0].Tips) < 2 || rows[1].Issue == "" {
		t.Fatal(rows, e)
	}
	b, _ := json.Marshal(rows)
	if bytes.Contains(b, []byte(cfg.Password)) || bytes.Contains(b, []byte(username)) {
		t.Fatal("credentials escaped on error")
	}
}
