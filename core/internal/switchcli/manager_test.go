package switchcli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"netpulse.mobile/internal/site"

	"golang.org/x/crypto/ssh"
)

func call(t *testing.T, m *Manager, op string, a input) response {
	t.Helper()
	body, _ := json.Marshal(a)
	req := httptest.NewRequest("POST", "/api/switch/"+op, bytes.NewReader(body))
	value, e := m.Handle(req, "switch/"+op)
	if e != nil {
		t.Fatal(e)
	}
	return value.(response)
}
func listener(t *testing.T) (net.Listener, int) {
	t.Helper()
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { ln.Close() })
	_, s, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(s)
	return ln, port
}
func observed(t *testing.T, m *Manager, sid, suffix string) response {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		p := call(t, m, "poll", input{Session: sid})
		if strings.Contains(p.Text, suffix) {
			return p
		}
		time.Sleep(time.Millisecond * 5)
	}
	t.Fatal("missing output", suffix)
	return response{}
}
func signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	s, e := ssh.NewSignerFromKey(key)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestSSHAcceptPinThenAuthenticateAndRunShell(t *testing.T) {
	ln, port := listener(t)
	s := signer(t)
	const secret = "fixture-password-513"
	var auth atomic.Int32
	config := &ssh.ServerConfig{PasswordCallback: func(m ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		auth.Add(1)
		if m.User() != "owner" || string(pw) != secret {
			return nil, io.EOF
		}
		return nil, nil
	}}
	config.AddHostKey(s)
	go func() {
		for {
			raw, e := ln.Accept()
			if e != nil {
				return
			}
			go func() {
				defer raw.Close()
				conn, cs, rs, e := ssh.NewServerConn(raw, config)
				if e != nil {
					return
				}
				defer conn.Close()
				go ssh.DiscardRequests(rs)
				for c := range cs {
					ch, requests, e := c.Accept()
					if e != nil {
						return
					}
					for req := range requests {
						req.Reply(req.Type == "pty-req" || req.Type == "shell", nil)
						if req.Type == "shell" {
							io.WriteString(ch, "Cisco IOS Software\r\nSW#")
							go func() {
								rd := bufio.NewReader(ch)
								for {
									cmd, err := rd.ReadString('\r')
									if err != nil {
										return
									}
									io.WriteString(ch, "got "+cmd+"\nSW#")
								}
							}()
						}
					}
				}
			}()
		}
	}()
	dir := t.TempDir()
	m := New(dir)
	a := input{Kind: "ssh", Host: "127.0.0.1", Port: port, User: "owner", Password: secret}
	first := call(t, m, "open", a)
	if !first.Confirm || first.Fingerprint != ssh.FingerprintSHA256(s.PublicKey()) || auth.Load() != 0 {
		t.Fatal("first connection must withhold credentials", first)
	}
	a.Fingerprint = first.Fingerprint
	a.Ticket = first.Ticket
	sid := call(t, m, "open", a).Session
	if sid == "" || auth.Load() != 1 {
		t.Fatal("missing authenticated shell")
	}
	if r := observed(t, m, sid, "SW#"); r.Vendor != "cisco" {
		t.Fatal(r)
	}
	call(t, m, "write", input{Session: sid, Line: "show version"})
	observed(t, m, sid, "got show version")
	risk := input{Session: sid, Line: "configure terminal"}
	p := call(t, m, "write", risk)
	if !p.Confirm || strings.Contains(call(t, m, "poll", input{Session: sid}).Text, risk.Line) {
		t.Fatal("unguarded write")
	}
	risk.Ticket = p.Ticket
	call(t, m, "write", risk)
	observed(t, m, sid, "got configure terminal")
	if !call(t, m, "write", risk).Confirm {
		t.Fatal("reused confirmation")
	}
	call(t, m, "close", input{Session: sid})
	a.Fingerprint = ""
	a.Ticket = ""
	restarted := New(dir)
	sid = call(t, restarted, "open", a).Session
	t.Cleanup(func() { call(t, restarted, "close", input{Session: sid}) })
	if sid == "" {
		t.Fatal("pin did not survive restart")
	}
	data, e := os.ReadFile(filepath.Join(dir, "ssh-known-hosts.json"))
	if e != nil || bytes.Contains(data, []byte(secret)) || bytes.Contains(data, []byte(a.User)) {
		t.Fatal("pin file includes credentials", e)
	}
	siteStore, e := site.Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	handoff := siteStore.Export()
	if bytes.Contains(handoff, []byte(secret)) || bytes.Contains(handoff, []byte(first.Fingerprint)) {
		t.Fatal("terminal credentials or host identity leaked into .netpulse.json")
	}
	if _, e = m.hostKey(ln.Addr().String(), ssh.FingerprintSHA256(signer(t).PublicKey()), input{}); e == nil {
		t.Fatal("changed fingerprint accepted")
	}
}
func TestTelnetOptionNegotiationAndInteractiveLogin(t *testing.T) {
	ln, port := listener(t)
	m := New(t.TempDir())
	done := make(chan error, 1)
	go func() {
		c, e := ln.Accept()
		if e != nil {
			done <- e
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(4 * time.Second))
		c.Write([]byte{iac})
		c.Write([]byte{will, 1, 'L', 'o', 'g', 'i', 'n', ':'})
		var opt [3]byte
		if _, e = io.ReadFull(c, opt[:]); e != nil {
			done <- e
			return
		}
		if !bytes.Equal(opt[:], []byte{iac, do, 1}) {
			done <- io.ErrUnexpectedEOF
			return
		}
		var line [7]byte
		_, e = io.ReadFull(c, line[:])
		if e != nil || string(line[:]) != "owner\r\x00" {
			done <- io.ErrUnexpectedEOF
			return
		}
		io.WriteString(c, "H3C Comware Software, Version 7.1\r\n<H3C>")
		done <- nil
	}()
	m.SetResolver(func(_ context.Context, host string) ([]net.IPAddr, error) {
		if host != "switch01.office" {
			return nil, io.EOF
		}
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	})
	sid := call(t, m, "open", input{Kind: "telnet", Host: "switch01.office", Port: port}).Session
	observed(t, m, sid, "Login:")
	a := input{Session: sid, Line: "owner"}
	p := call(t, m, "write", a)
	a.Ticket = p.Ticket
	call(t, m, "write", a)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if p := observed(t, m, sid, "<H3C>"); p.Vendor != "h3c-v7" || strings.Contains(p.Text, "\ufffd") {
		t.Fatal(p)
	}
	call(t, m, "close", input{Session: sid})
}
func TestUSBRequiresExplicitAuthorization(t *testing.T) {
	m := New(t.TempDir())
	a := input{Session: "usb:dev1", Line: "show version"}
	if p := call(t, m, "guard", a); p != (response{Allowed: true}) {
		t.Fatal("read-only operation", p)
	}
	a.Line = "configure terminal"
	p := call(t, m, "guard", a)
	if !p.Confirm || p.Allowed || p.Ticket == "" {
		t.Fatal("missing challenge", p)
	}
	a.Ticket = p.Ticket
	if p := call(t, m, "guard", a); p != (response{Allowed: true}) {
		t.Fatal("missing write authorization", p)
	}
	p = call(t, m, "guard", a)
	if !p.Confirm || p.Allowed || p.Ticket == a.Ticket {
		t.Fatal("ticket replay", p)
	}
	a.Ticket = p.Ticket
	g := m.grants[a.Ticket]
	g.until = time.Now().Add(-time.Second)
	m.grants[a.Ticket] = g
	p = call(t, m, "guard", a)
	if !p.Confirm || p.Allowed || p.Ticket == a.Ticket {
		t.Fatal("expired ticket", p)
	}
}
func TestGuardBoundToExactSessionAndLine(t *testing.T) {
	m := New(t.TempDir())
	a := input{Session: "usb:dev1", Line: "reload"}
	first := call(t, m, "guard", a)
	if !first.Confirm {
		t.Fatal(first)
	}
	a.Ticket = first.Ticket
	a.Session = "usb:dev2"
	if !call(t, m, "guard", a).Confirm {
		t.Fatal("cross-session reuse")
	}
	a.Ticket = call(t, m, "guard", a).Ticket
	a.Line = "write memory"
	if !call(t, m, "guard", a).Confirm {
		t.Fatal("different operation accepted")
	}
	for _, line := range []string{"show version | save flash", "show version;reload", "y", ""} {
		if p, _ := m.guard(input{Line: line}); !p.Confirm {
			t.Fatal(line)
		}
	}
	for _, line := range []string{"a\nb", "a\rb", "a\x1bb"} {
		if _, e := m.guard(input{Line: line}); e == nil {
			t.Fatal(line)
		}
	}
	if _, e := m.open(context.Background(), input{Kind: "ssh", Host: "ssh://test", Port: 22}); e == nil {
		t.Fatal("invalid host")
	}
}
func TestTDRAndKnownVendorBanners(t *testing.T) {
	for sample, want := range map[string]string{"Huawei Versatile Routing Platform": "huawei", "Cisco IOS XE": "cisco", "H3C Comware, Version 5.20": "h3c-v5", "Ruijie RGOS": "ruijie", "ZXR10": "zte", "TP-Link": "tplink", "switch#": ""} {
		if got := Detect(sample); got != want {
			t.Fatal(sample, got)
		}
	}
	if p, e := planTDR("cisco", "Gi1/0/1", ""); e != nil || p.Result == "" || p.Command == "" {
		t.Fatal(p, e)
	}
	if _, e := planTDR("cisco", "Gi1/0/1\nreboot", ""); e == nil {
		t.Fatal("invalid interface")
	}
	if _, e := planTDR("h3c", "GigabitEthernet1/0/1", "[SW-GigabitEthernet1/0/2]"); e == nil {
		t.Fatal("wrong interface")
	}
	if p, e := planTDR("h3c-v7", "GigabitEthernet1/0/1", "[SW-GigabitEthernet1/0/1]"); e != nil || p.Command != "virtual-cable-test" {
		t.Fatal(p, e)
	}
}
