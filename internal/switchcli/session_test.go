package switchcli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"golang.org/x/crypto/ssh"
	"io"
	"net"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTDR(t *testing.T) {
	cases := map[string]string{"huawei": "Pair C length(meters): 27\nPair C state: Open", "h3c": "Pair C length: 27 meters\nPair C state: Abnormal (open)", "ruijie": "pair state length(meters)\nC Open 27", "cisco": "Gi1/0/3 auto Pair C 27 +/- 5 meters Pair C Open"}
	for vendor, raw := range cases {
		p := ParseTDR(raw)
		if len(p) != 1 || p[0].Pair != "C" || p[0].State != "开路" || p[0].Meters == nil || *p[0].Meters != 27 {
			t.Fatal(vendor, p)
		}
		for _, task := range append(append([]string{}, keys...), "tdr") {
			if _, e := Plan(vendor, task, "GE1/0/1"); e != nil {
				t.Fatal(e)
			}
		}
	}
	p := ParseTDR("Pair A state: OK\nPair B state: Short")
	if len(p) != 2 || p[0].State != "正常" || p[1].State != "短路" || p[0].Meters != nil {
		t.Fatal(p)
	}
	if _, e := Plan("cisco", "tdr", "Gi1/0/1;reload"); e == nil {
		t.Fatal("invalid interface accepted")
	}
}
func TestGuard(t *testing.T) {
	for _, s := range []string{"REBoot", "reload", "reset", "erase flash", "format", "shutdown", "undo foo", "no ip routing", "delete", "write", "save", "commit", "sysname foo", "shut", "show logging; reload", "line-detect", "y", "show logging\nreload"} {
		if risk, _ := NeedsApproval(s); !risk {
			t.Fatal(s)
		}
	}
	if risk, e := NeedsApproval("show logging"); risk || e != nil {
		t.Fatal(risk, e)
	}
	if _, e := NeedsApproval("re\nload"); e == nil {
		t.Fatal("multi-line input")
	}
}
func TestTelnet(t *testing.T) {
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	done := make(chan error, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			done <- e
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(3 * time.Second))
		_, e = c.Write([]byte{255, 251, 1})
		if e == nil {
			var b [3]byte
			_, e = io.ReadFull(c, b[:])
			if e == nil && !bytes.Equal(b[:], []byte{255, 254, 1}) {
				e = errors.New("IAC response")
			}
		}
		if e == nil {
			_, e = io.WriteString(c, "SW#")
		}
		if e == nil {
			line, err := bufio.NewReader(c).ReadString('\n')
			if err != nil || strings.TrimSpace(line) != "show logging" {
				e = errors.New("unexpected command")
			}
		}
		if e == nil {
			_, e = io.WriteString(c, "ok\r\nSW#")
		}
		done <- e
	}()
	ctx, stop := context.WithTimeout(context.Background(), 4*time.Second)
	defer stop()
	s, e := Connect(ctx, Config{Protocol: "telnet", Address: ln.Addr().String()}, "", nil)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.Ready(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.Send("reload", false); e == nil {
		t.Fatal("unapproved command sent")
	}
	v, e := s.Execute(ctx, []string{"show logging"}, false)
	if e != nil || !strings.Contains(v, "ok") {
		t.Fatal(v, e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
}
func TestSSHVerifiedBeforePassword(t *testing.T) {
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	host, e := ssh.NewSignerFromKey(key)
	if e != nil {
		t.Fatal(e)
	}
	var attempts atomic.Int32
	srv := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
		attempts.Add(1)
		if string(p) != "test-only-password" {
			return nil, errors.New("denied")
		}
		return nil, nil
	}}
	srv.AddHostKey(host)
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	defer func() { ln.Close(); wg.Wait() }()
	go func() {
		defer wg.Done()
		for {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				c.SetDeadline(time.Now().Add(8 * time.Second))
				cc, channels, requests, e := ssh.NewServerConn(c, srv)
				if e != nil {
					return
				}
				defer cc.Close()
				go ssh.DiscardRequests(requests)
				for nc := range channels {
					ch, r, e := nc.Accept()
					if e != nil {
						return
					}
					for req := range r {
						ok := req.Type == "pty-req" || req.Type == "shell"
						req.Reply(ok, nil)
						if req.Type == "shell" {
							io.WriteString(ch, "SW#")
							break
						}
					}
					line, _ := bufio.NewReader(ch).ReadString('\n')
					if strings.TrimSpace(line) == "show logging" {
						io.WriteString(ch, "fixture log\r\nSW#")
					}
					ch.Close()
				}
			}(c)
		}
	}()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx, stop := context.WithTimeout(context.Background(), 7*time.Second)
	defer stop()
	cfg := Config{Protocol: "ssh", Address: ln.Addr().String(), User: "operator", Remember: true}
	_, e = Connect(ctx, cfg, "test-only-password", db)
	var challenge KeyCheck
	if !errors.As(e, &challenge) || attempts.Load() != 0 {
		t.Fatal("first contact", e, attempts.Load())
	}
	cfg.Fingerprint = challenge.Fingerprint
	s, e := Connect(ctx, cfg, "test-only-password", db)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Ready(ctx); e != nil {
		s.Close()
		t.Fatal(e)
	}
	log, e := s.Execute(ctx, []string{"show logging"}, false)
	s.Close()
	if e != nil || !strings.Contains(log, "fixture log") {
		t.Fatal(log, e)
	}
	slot := vault.Slot{Namespace: "ssh", Name: keyName(cfg.Address + "\x00" + cfg.User)}
	ct, e := slot.Cipher(ctx, db)
	if e != nil || len(ct) == 0 || bytes.Contains(ct, []byte("test-only-password")) {
		t.Fatal("password storage")
	}
	cfg.Fingerprint = ""
	s, e = Connect(ctx, cfg, "", db)
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	if e = db.PutDocument(ctx, "switch-host-key", keyName(cfg.Address), "other-host"); e != nil {
		t.Fatal(e)
	}
	_, e = Connect(ctx, cfg, "", db)
	if e == nil || attempts.Load() != 2 {
		t.Fatal("changed key", e, attempts.Load())
	}
}

func TestConfirmedMeasureSequence(t *testing.T) {
	client, device := net.Pipe()
	s := &Session{wire: client, done: make(chan struct{})}
	go s.pump()
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, e := s.Measure(ctx, "huawei", "GE1/0/3", false); e == nil {
		t.Fatal("TDR confirmation bypassed")
	}
	finished := make(chan error, 1)
	go func() {
		defer device.Close()
		device.SetDeadline(time.Now().Add(3 * time.Second))
		reader := bufio.NewReader(device)
		for _, step := range [][2]string{{"system-view", "[SW]"}, {"interface GE1/0/3", "[SW-GE1/0/3]"}, {"virtual-cable-test", "Continue? [Y/N]:"}, {"y", "Pair C length(meters): 27\nPair C state: Open\n[SW-GE1/0/3]"}, {"return", "<SW>"}} {
			line, e := reader.ReadString('\n')
			if e != nil || strings.TrimSpace(line) != step[0] {
				finished <- errors.New("wrong command or missing approval")
				return
			}
			if _, e = io.WriteString(device, step[1]); e != nil {
				finished <- e
				return
			}
		}
		finished <- nil
	}()
	pairs, e := s.Measure(ctx, "huawei", "GE1/0/3", true)
	if e != nil || len(pairs) != 1 || pairs[0].State != "开路" {
		t.Fatal(pairs, e)
	}
	if e = <-finished; e != nil {
		t.Fatal(e)
	}
}
func TestCancelStalledWrite(t *testing.T) {
	client, device := net.Pipe()
	defer device.Close()
	s := &Session{wire: client, done: make(chan struct{})}
	go s.pump()
	defer s.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	if _, err := s.Execute(ctx, []string{"show logging"}, false); err == nil {
		t.Fatal("stalled write succeeded")
	}
	select {
	case <-s.done:
	case <-time.After(time.Second):
		t.Fatal("reader did not stop")
	}
}
