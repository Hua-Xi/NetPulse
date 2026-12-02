package cctvrtsp

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"
	"time"

	"netpulse.mobile/internal/cctvguard"
)

type camera struct {
	net.Conn
	reader *textproto.Reader
}

func (c *camera) read(method, address string) (textproto.MIMEHeader, error) {
	line, err := c.reader.ReadLine()
	if err != nil {
		return nil, err
	}
	if line != method+" "+address+" RTSP/1.0" {
		return nil, fmt.Errorf("unexpected method or request target for %s", method)
	}
	return c.reader.ReadMIMEHeader()
}

func (c *camera) reply(req textproto.MIMEHeader, status, headers, body string) error {
	_, err := fmt.Fprintf(c, "RTSP/1.0 %s\r\nCSeq: %s\r\n%sContent-Length: %d\r\n\r\n%s", status, req.Get("CSeq"), headers, len(body), body)
	return err
}

func mock(t *testing.T, handler func(*camera, string) error) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := "rtsp://" + listener.Addr().String() + "/live"
	done := make(chan error, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(8 * time.Second))
		done <- handler(&camera{c, textproto.NewReader(bufio.NewReader(c))}, address)
	}()
	t.Cleanup(func() {
		listener.Close()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(9 * time.Second):
			t.Error("mock camera did not stop")
		}
	})
	return address
}

func packet(sequence uint16, stamp uint32) []byte {
	p := make([]byte, 13)
	p[0], p[1] = 0x80, 96
	binary.BigEndian.PutUint16(p[2:], sequence)
	binary.BigEndian.PutUint32(p[4:], stamp)
	binary.BigEndian.PutUint32(p[8:], 123)
	return p
}

func (c *camera) frame(channel byte, p []byte) error {
	header := []byte{'$', channel, 0, 0}
	binary.BigEndian.PutUint16(header[2:], uint16(len(p)))
	_, err := c.Write(append(header, p...))
	return err
}

func TestVideoProbeWithBasicChallenge(t *testing.T) {
	address := mock(t, func(c *camera, address string) error {
		h, err := c.read("DESCRIBE", address)
		if err != nil {
			return err
		}
		if h.Get("Authorization") != "" {
			return errors.New("unexpected preemptive credentials")
		}
		if err = c.reply(h, "401 Unauthorized", "WWW-Authenticate: Basic realm=\"mock\"\r\n", ""); err != nil {
			return err
		}
		h, err = c.read("DESCRIBE", address)
		if err != nil {
			return err
		}
		if h.Get("Authorization") != "Basic dTpw" {
			return errors.New("missing requested credentials")
		}
		sdp := "v=0\r\nm=audio 0 RTP/AVP 8\r\na=control:audio\r\nm=video 0 RTP/AVP 96\r\na=rtpmap:96 H264/90000\r\na=control:track1\r\n"
		if err = c.reply(h, "200 OK", "Content-Base: "+address+"/\r\n", sdp); err != nil {
			return err
		}
		h, err = c.read("SETUP", address+"/track1")
		if err != nil {
			return err
		}
		if err = c.reply(h, "200 OK", "Session: sample;timeout=30\r\nTransport: RTP/AVP/TCP;unicast;interleaved=6-7\r\n", ""); err != nil {
			return err
		}
		h, err = c.read("PLAY", address)
		if err != nil {
			return err
		}
		if h.Get("Session") != "sample" {
			return errors.New("missing session")
		}
		if err = c.reply(h, "200 OK", "", ""); err != nil {
			return err
		}
		if err = c.frame(7, packet(8000, 8000)); err != nil {
			return err
		}
		for _, v := range []struct {
			seq uint16
			ts  uint32
		}{{65534, 0}, {0, 9000}, {65535, 9000}, {0, 9000}, {2, 18000}} {
			if err = c.frame(6, packet(v.seq, v.ts)); err != nil {
				return err
			}
		}
		_, err = c.read("TEARDOWN", address)
		return err
	})
	r, err := probe(context.Background(), Request{URL: address, Username: "u", Password: "p", Seconds: 1, IncludeEvidence: true}, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.SourceIP != "127.0.0.1" || r.Lost != 1 || r.Frames != 3 || r.Packets != 4 || r.LossPercent != 20 || r.FPS < 2 || r.FPS > 3.1 || r.Codec != "H264" || r.Transport != "RTP/TCP" {
		t.Fatalf("unexpected report %+v", r)
	}
}

func TestAuthFailureTripsOnlyThisTarget(t *testing.T) {
	for _, locked := range []bool{false, true} {
		t.Run(fmt.Sprint("locked=", locked), func(t *testing.T) {
			cctvguard.Unlock("127.0.0.1")
			t.Cleanup(func() { cctvguard.Unlock("127.0.0.1") })
			address := mock(t, func(c *camera, address string) error {
				h, err := c.read("DESCRIBE", address)
				if err != nil {
					return err
				}
				msg := ""
				if locked {
					msg = "Account Locked"
				}
				if err = c.reply(h, "401 Unauthorized", "WWW-Authenticate: Basic realm=\"sample\"\r\n", msg); err != nil {
					return err
				}
				if !locked {
					h, err = c.read("DESCRIBE", address)
					if err != nil {
						return err
					}
					if err = c.reply(h, "401 Unauthorized", "", "secret-from-server"); err != nil {
						return err
					}
				}
				if _, err = c.reader.ReadLine(); err == nil {
					return errors.New("another request after auth failure")
				}
				return nil
			})
			_, err := probe(context.Background(), Request{URL: address, Username: "u", Password: "p", Seconds: 1}, true)
			if !errors.Is(err, errAuth) {
				t.Fatalf("incorrect auth error %v", err)
			}
			if release, e := cctvguard.Acquire(context.Background(), "127.0.0.1"); e == nil {
				release()
				t.Fatal("target did not trip")
			}
			release, err := cctvguard.Acquire(context.Background(), "127.0.0.2")
			if err != nil {
				t.Fatal(err)
			}
			release()
		})
	}
}

func TestDigestChallenge(t *testing.T) {
	a := auth{user: "Mufasa", pass: "Circle Of Life"}
	if err := a.challenge(`Digest realm="testrealm@host.com", qop="auth,auth-int", nonce="dcd98b7102dd2f0e8b11d0f600bfb0c093", opaque="5ccc069c403ebaf9f0171e9517f40e41"`); err != nil {
		t.Fatal(err)
	}
	a.cnonce = "0a4f113b"
	got := a.authorization("GET", "/dir/index.html")
	if !strings.Contains(got, `response="6629fae49393a05397450978507c4ef1"`) || strings.Contains(got, a.pass) {
		t.Fatal("Digest does not match the RFC example")
	}
	if err := a.challenge(`Digest realm="bad", nonce="x", qop="auth-int"`); err == nil {
		t.Fatal("unsupported challenge accepted")
	}
}

func TestLegacyChallengeWithoutQOP(t *testing.T) {
	a := auth{user: "viewer", pass: "password"}
	if err := a.challenge(`Digest realm="camera", nonce="nonce", algorithm=SHA-256`); err != nil {
		t.Fatal(err)
	}
	got := a.authorization("DESCRIBE", "rtsp://192.168.1.2/live")
	if !strings.Contains(got, `response="c08c1d89798ce508c0ca770072f6a6d1d5e6e1ec901ee7af0aeb7e5e9ee9e24a"`) || strings.Contains(got, "cnonce") || strings.Contains(got, a.pass) {
		t.Fatal("invalid SHA-256 challenge response")
	}
}

func TestRejectOffTargetTracksAndMalformedRTP(t *testing.T) {
	u, err := target("rtsp://127.0.0.1/live", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, control := range []string{"rtsp://127.0.0.2/video", "rtsp://127.0.0.1:8888/video", "rtsp://login@127.0.0.1/live", "http://127.0.0.1/live"} {
		if _, err := resolveTrack(u, "", control); err == nil {
			t.Errorf("accepted %s", control)
		}
	}
	s := sample{received: map[int]bool{}, frames: map[uint32]bool{}}
	for _, first := range []byte{0x90, 0x81, 0xa0} {
		p := packet(1, 1)
		p[0] = first
		if err := s.add(p, 96); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.received) != 0 {
		t.Fatal("invalid packet affected counters")
	}
}

func TestRequestsAndTips(t *testing.T) {
	for _, raw := range []string{"rtsp://8.8.8.8/live", "rtsp://127.0.0.1/live", "rtsp://user:pw@192.168.1.1/live", "rtsp://localhost/live", "rtsp://224.0.0.1/live", "rtsp://127.0.0.1:0/live", "rtsp://127.0.0.1/\r\n"} {
		if _, err := target(raw, false); err == nil {
			t.Errorf("accepted invalid address")
		}
	}
	if v, e := Handle(httptest.NewRequest(http.MethodGet, "/", nil), "rtsp-tips"); e != nil || len(v.([]tip)) != 14 {
		t.Fatal("missing local tips")
	}
	if _, e := Handle(httptest.NewRequest(http.MethodGet, "/", nil), "rtsp"); e == nil {
		t.Fatal("accepted incorrect method")
	}
}
