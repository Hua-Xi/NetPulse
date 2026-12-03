// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

const (
	resetTestSerial  = "TEST-CAMERA-123456789"
	resetTestCode    = "G0b3eC70"
	resetTestSession = "102030405060708090A0B0C0D0E0F000"
)

type resetTestPacket struct {
	XMLName                          xml.Name `xml:"Probe"`
	Uuid, MAC, Types, Code, Password string
}

type resetTestCamera struct {
	wireTestPair
	done   <-chan error
	cancel context.CancelFunc
	ids    map[string]bool
}

func startResetTest(t *testing.T, password string, timeout time.Duration) *resetTestCamera {
	return startSelectedResetTest(t, password, timeout, false)
}
func startSelectedResetTest(t *testing.T, password string, timeout time.Duration, requireActive bool) *resetTestCamera {
	t.Helper()
	pair := newWireTestPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		loop := net.IPv4(127, 0, 0, 1)
		done <- exchangeSADPReset(ctx, pair.radio, pair.nic.Index, loop, pair.group, wireTestMAC, loop, resetTestSerial, resetTestCode, password, requireActive)
	}()
	return &resetTestCamera{pair, done, cancel, make(map[string]bool)}
}

func (c *resetTestCamera) next(t *testing.T, typ string) (resetTestPacket, *net.UDPAddr) {
	t.Helper()
	buf := make([]byte, 4096)
	n, from, err := c.camera.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	var p resetTestPacket
	if err = xml.Unmarshal(buf[:n], &p); err != nil {
		t.Fatal(err)
	}
	if p.Types != typ || p.Uuid == "" || c.ids[p.Uuid] || !from.IP.IsLoopback() {
		t.Fatalf("expected fresh %s request on loopback; received %s", typ, p.Types)
	}
	if (typ != "inquiry" || p.MAC != "") && p.MAC != wireTestMAC {
		t.Fatal("request did not select the expected camera")
	}
	c.ids[p.Uuid] = true
	return p, from
}

func (c *resetTestCamera) send(t *testing.T, id, mac, fields string, dst *net.UDPAddr) {
	t.Helper()
	packet := ipv4.NewPacketConn(c.camera)
	control := &ipv4.ControlMessage{Src: net.IPv4(127, 0, 0, 1), IfIndex: c.nic.Index}
	if _, err := packet.WriteTo(wireTestReply(id, mac, fields), control, dst); err != nil {
		t.Fatal(err)
	}
}

func (c *resetTestCamera) identify(t *testing.T, serial string) {
	t.Helper()
	q, dst := c.next(t, "inquiry")
	c.send(t, q.Uuid, wireTestMAC, "<IPv4Address>127.0.0.1</IPv4Address><DeviceSN>"+serial+"</DeviceSN>", dst)
}

func resetTestPublicKey(t *testing.T, q resetTestPacket) *rsa.PublicKey {
	t.Helper()
	pubDER, err := base64.StdEncoding.DecodeString(q.Code)
	if err != nil {
		t.Fatal("invalid public key encoding")
	}
	pub, err := x509.ParsePKCS1PublicKey(pubDER)
	if err != nil || pub.N.BitLen() != 1024 || q.Password != "" ||
		len(pubDER) != 140 || len(q.Code) != 188 || !strings.HasPrefix(q.Code, "MIGJAoGB") {
		t.Fatal("expected a PKCS#1 1024-bit public key and no password at exchange")
	}
	return pub
}

// The simulated camera encrypts the session text with the public key from this
// request. Decryption of the password below is independent of the client code.
func resetTestExchangeReply(t *testing.T, pub *rsa.PublicKey, session string) string {
	t.Helper()
	enc, err := rsa.EncryptPKCS1v15(rand.Reader, pub, []byte(session))
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(enc)
	return "<Result>success</Result><Code> \n" + encoded[:64] + "\r\n" + encoded[64:] + "\t </Code>"
}

func (c *resetTestCamera) keyExchange(t *testing.T, session string) (resetTestPacket, *net.UDPAddr) {
	t.Helper()
	q, dst := c.next(t, "exchangecode")
	pub := resetTestPublicKey(t, q)
	c.send(t, q.Uuid, wireTestMAC, resetTestExchangeReply(t, pub, session), dst)
	return q, dst
}

func (c *resetTestCamera) assertQuiet(t *testing.T) {
	t.Helper()
	if err := c.camera.SetReadDeadline(time.Now().Add(30 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	var body [4096]byte
	_, _, err := c.camera.ReadFromUDP(body[:])
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("unexpected extra request or socket error: %v", err)
	}
}

func TestSADPResetOfficialCodeAndPasswordEncoding(t *testing.T) {
	seenKeys := map[string]bool{}
	for i, pw := range []string{"Ab1!2345", "1234567890Ab!xyz", "Ab1!你好"} {
		c := startResetTest(t, pw, 3*time.Second)
		c.identify(t, resetTestSerial)
		sessions := []string{resetTestSession, "1234567890123456", "\xff\x00" + strings.Repeat("A", 17) + "\x00\x00"}
		session := sessions[i]
		exchange, dst := c.keyExchange(t, session)
		if seenKeys[exchange.Code] {
			t.Fatal("operation reused another operation's public key")
		}
		seenKeys[exchange.Code] = true
		// Delayed copies from the previous exchange and acknowledgments from
		// another device cannot confirm the password write.
		q, from := c.next(t, "reset")
		c.send(t, exchange.Uuid, wireTestMAC, "<Result>failed</Result>", dst)
		c.send(t, q.Uuid, "aa-bb-cc-dd-ee-02", "<Result>failed</Result>", from)
		if q.Code != resetTestCode {
			t.Fatal("leading zero or official per-device code was lost")
		}
		ciphertext, err := base64.StdEncoding.DecodeString(q.Password)
		if err != nil || len(ciphertext) != 32 {
			t.Fatal("password encoding did not contain two AES blocks")
		}
		key := []byte(session[:16])
		cipher, err := aes.NewCipher(key)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 32)
		cipher.Decrypt(got[:16], ciphertext[:16])
		cipher.Decrypt(got[16:], ciphertext[16:])
		want := make([]byte, 32)
		copy(want, key)
		copy(want[16:], pw)
		if !bytes.Equal(got, want) {
			t.Fatal("decrypted blocks differ from the session prefix and zero-padded password")
		}
		ackDestination := from
		if i == 1 {
			ackDestination = &net.UDPAddr{IP: c.group.IP, Port: from.Port}
		}
		c.send(t, strings.ToLower(q.Uuid), "AA:BB:CC:DD:EE:FF", "<Result>success</Result>", ackDestination)
		if err = <-c.done; err != nil {
			t.Fatal(err)
		}
		c.assertQuiet(t)
	}
}

func TestSADPResetRejectsUnusableExchange(t *testing.T) {
	for _, scenario := range []string{"serial-mismatch", "refusal", "base64-length", "base64-format", "rsa-decrypt", "short-session"} {
		t.Run(scenario, func(t *testing.T) {
			c := startResetTest(t, "GoodPass9", 2*time.Second)
			want := ""
			if scenario == "serial-mismatch" {
				c.identify(t, "OTHER-DEVICE")
			} else {
				c.identify(t, resetTestSerial)
				q, dst := c.next(t, "exchangecode")
				pub := resetTestPublicKey(t, q)
				var body string
				switch scenario {
				case "refusal":
					body = "<Result>failed</Result>"
				case "base64-length":
					body = "<Result>success</Result><Code>AAAA</Code>"
					want = "Base64 密钥长度异常"
				case "base64-format":
					body = "<Result>success</Result><Code>" + strings.Repeat("?", base64.StdEncoding.EncodedLen(pub.Size())) + "</Code>"
					want = "Base64 密钥格式无效"
				case "rsa-decrypt":
					bad := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, 128))
					body = "<Result>success</Result><Code>" + bad + "</Code>"
					want = "RSA 解密"
				case "short-session":
					body = resetTestExchangeReply(t, pub, resetTestSession[:15])
					want = "不足 16 字节"
				}
				c.send(t, q.Uuid, wireTestMAC, body, dst)
			}
			err := <-c.done
			if err == nil || errors.Is(err, ErrSADPResetUnconfirmed) || !strings.Contains(err.Error(), want) {
				t.Fatal("failure before write did not abort with the right reason", err)
			}
			c.assertQuiet(t)
		})
	}
}

func TestSADPResetCompletionStates(t *testing.T) {
	const password = "ResetTest$1"
	for _, scenario := range []string{"wrong-code", "lost-ack", "unrelated-ack", "cancel-after-send", "missing-result"} {
		t.Run(scenario, func(t *testing.T) {
			deadline := 2 * time.Second
			if scenario == "lost-ack" || scenario == "unrelated-ack" || scenario == "missing-result" {
				deadline = 650 * time.Millisecond
			}
			c := startResetTest(t, password, deadline)
			c.identify(t, resetTestSerial)
			c.keyExchange(t, resetTestSession)
			q, dst := c.next(t, "reset")
			switch scenario {
			case "wrong-code":
				c.send(t, q.Uuid, wireTestMAC, "<Result>failed</Result>", dst)
			case "missing-result":
				c.send(t, q.Uuid, wireTestMAC, "<Other>unknown</Other>", dst)
			case "cancel-after-send":
				c.cancel()
			case "unrelated-ack":
				c.send(t, "different-request", wireTestMAC, "<Result>success</Result>", dst)
				c.send(t, q.Uuid, "aa-bb-cc-dd-ee-04", "<Result>success</Result>", dst)
				other, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 2)})
				if err != nil {
					t.Fatal(err)
				}
				defer other.Close()
				if _, err = other.WriteToUDP(wireTestReply(q.Uuid, wireTestMAC, "<Result>success</Result>"), dst); err != nil {
					t.Fatal(err)
				}
			}
			err := <-c.done
			if err == nil || errors.Is(err, ErrSADPResetUnconfirmed) != (scenario != "wrong-code") {
				t.Fatal("incorrect device outcome", err)
			}
			for _, secret := range []string{password, resetTestCode, resetTestSession, q.Password} {
				if strings.Contains(err.Error(), secret) {
					t.Fatal("error exposed private input or exchange data")
				}
			}
			c.assertQuiet(t)
		})
	}
}

func TestSADPResetInputChecks(t *testing.T) {
	type selection struct {
		index                           int
		mac, ip, serial, code, password string
	}
	base := selection{7, "AA:BB:CC:DD:EE:FF", "192.0.2.20", resetTestSerial, resetTestCode, "Go-Test1"}
	for _, tc := range []struct {
		name string
		edit func(*selection)
		ok   bool
	}{
		{"valid 8-byte", func(s *selection) {}, true},
		{"valid 16-byte", func(s *selection) { s.password = "1234abcD1234abcD" }, true},
		{"no interface", func(s *selection) { s.index = 0 }, false},
		{"bad MAC", func(s *selection) { s.mac = "ff:ff:ff:ff:ff:ff" }, false},
		{"multicast IP", func(s *selection) { s.ip = "239.0.0.1" }, false},
		{"missing serial", func(s *selection) { s.serial = "" }, false},
		{"seven digits", func(s *selection) { s.code = "1234567" }, false},
		{"nine digits", func(s *selection) { s.code = "123456789" }, false},
		{"mixed alphanumeric", func(s *selection) { s.code = "Ag3456B8" }, true},
		{"vendor sample", func(s *selection) { s.code = "8073eccb" }, true},
		{"full width", func(s *selection) { s.code = "１２３４５６７８" }, false},
		{"punctuation", func(s *selection) { s.code = "G.345678" }, false},
		{"trailing newline", func(s *selection) { s.code = "G0345678\n" }, false},
		{"short password", func(s *selection) { s.password = "1234Ab!" }, false},
		{"long password", func(s *selection) { s.password = "1234567890Ab!xyzw" }, false},
		{"multibyte over limit", func(s *selection) { s.password = "中文密码一二" }, false},
		{"NUL in password", func(s *selection) { s.password = "Pass\x00word" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := base
			tc.edit(&s)
			err := validateResetSelection(s.index, s.mac, s.ip, s.serial, s.code, s.password)
			if (err == nil) != tc.ok {
				t.Fatalf("validation mismatch: %v", err)
			}
		})
	}
}

func TestBatchResetRequiresLiveActivatedState(t *testing.T) {
	for _, state := range []string{"", "false", "unknown", "true"} {
		t.Run("reported-"+state, func(t *testing.T) {
			c := startSelectedResetTest(t, "GoodPass9", 2*time.Second, true)
			q, dst := c.next(t, "inquiry")
			c.send(t, q.Uuid, wireTestMAC, "<DeviceSN>"+resetTestSerial+"</DeviceSN><Activated>"+state+"</Activated>", dst)
			if state == "true" {
				q, dst = c.next(t, "exchangecode")
				c.send(t, q.Uuid, wireTestMAC, "<Result>failed</Result>", dst)
			}
			err := <-c.done
			if err == nil || strings.Contains(err.Error(), "已跳过") != (state != "true") {
				t.Fatal("unexpected result", err)
			}
			c.assertQuiet(t)
		})
	}
}

func TestSADPReceiptCodeIsEscapedAndSentOnce(t *testing.T) {
	const receipt = "<Encrypt>Sample&amp;Data</Encrypt>\r\n"
	if err := CheckSADPReceipt([]byte(receipt), resetTestSerial); err != nil {
		t.Fatal(err)
	}
	if err := CheckSADPReceipt([]byte(base64.StdEncoding.EncodeToString(make([]byte, 130))+resetTestSerial), resetTestSerial); err == nil {
		t.Fatal("accepted an outgoing application as a receipt")
	}
	for _, tc := range []struct {
		result string
		err    error
	}{
		{"success", nil}, {"rejected", ErrSADPResetRejected}, {"riskPassword", ErrSADPResetRejected}, {"", ErrSADPResetUnconfirmed},
	} {
		pair := newWireTestPair(t)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan error, 1)
		c := &resetTestCamera{pair, done, cancel, make(map[string]bool)}
		go func() {
			loop := net.IPv4(127, 0, 0, 1)
			done <- exchangeSADPReset(ctx, pair.radio, pair.nic.Index, loop, pair.group, wireTestMAC, loop, resetTestSerial, receipt, "Demo1234", false)
		}()
		c.identify(t, resetTestSerial)
		c.keyExchange(t, resetTestSession)
		q, from := c.next(t, "reset")
		if q.Code != receipt {
			t.Fatal("receipt changed in transit")
		}
		c.send(t, q.Uuid, wireTestMAC, "<Result>"+tc.result+"</Result>", from)
		if err := <-done; !errors.Is(err, tc.err) {
			t.Fatalf("result %q, got %v, want %v", tc.result, err, tc.err)
		}
		c.assertQuiet(t)
		cancel()
	}
}

func TestSADPActivationUsesFreshStateAndWritesOnce(t *testing.T) {
	for _, tc := range []struct{ active, replyMAC string }{
		{"true", wireTestMAC},
		{"", wireTestMAC},
		{"false", wireTestMAC},
		{"false", ""}, // Some camera firmware omits MAC on exchange and activation replies.
	} {
		pair := newWireTestPair(t)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan error, 1)
		c := &resetTestCamera{pair, done, cancel, make(map[string]bool)}
		go func() {
			loop := net.IPv4(127, 0, 0, 1)
			done <- exchangeSelectedSADPWrite(ctx, pair.radio, pair.nic.Index, loop, pair.group, wireTestMAC, loop, resetTestSerial, "", "Local123!", false, "activate")
		}()
		q, from := c.next(t, "inquiry")
		c.send(t, q.Uuid, wireTestMAC, "<DeviceSN>"+resetTestSerial+"</DeviceSN><Activated>"+tc.active+"</Activated>", from)
		if tc.active == "false" {
			q, from = c.next(t, "exchangecode")
			pub := resetTestPublicKey(t, q)
			c.send(t, q.Uuid, tc.replyMAC, resetTestExchangeReply(t, pub, resetTestSession), from)
			q, from = c.next(t, "activate")
			if q.Code != "" || q.Password == "" {
				t.Fatal("invalid activation packet")
			}
			c.send(t, q.Uuid, tc.replyMAC, "<IPv4Address>127.0.0.2</IPv4Address><Result>failed</Result>", from)
			c.send(t, q.Uuid, tc.replyMAC, "<Result>success</Result>", from)
		}
		if err := <-done; (err == nil) != (tc.active == "false") {
			t.Fatalf("activation %q (reply MAC %q): %v", tc.active, tc.replyMAC, err)
		}
		c.assertQuiet(t)
		cancel()
	}
}
