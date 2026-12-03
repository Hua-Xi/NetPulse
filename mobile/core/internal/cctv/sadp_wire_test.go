// SPDX-License-Identifier: GPL-3.0-only

package cctv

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
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

const wireTestMAC = "aa-bb-cc-dd-ee-ff"

func wireTestReply(id, mac, content string) []byte {
	macField := ""
	if mac != "" {
		macField = "<MAC>" + mac + "</MAC>"
	}
	return []byte("<ProbeMatch><Uuid>" + id + "</Uuid>" + macField + content + "</ProbeMatch>")
}

func TestWireValidation(t *testing.T) {
	for _, s := range []string{"AA:BB:CC:DD:EE:FF", "aa-bb-cc-dd-ee-ff", "aabb.ccdd.eeff"} {
		if wireMAC(s) != wireTestMAC {
			t.Fatal("could not normalize", s)
		}
	}
	for _, s := range []string{"", "FF:FF:FF:FF:FF:FF", "00:00:00:00:00:00", "aa:bb:cc:dd:ee:ff:00:02", "aa</MAC>"} {
		if wireMAC(s) != "" {
			t.Fatal("accepted invalid MAC", s)
		}
	}
	for _, s := range []string{"<B/>", "<ProbeMatch>", "<ProbeMatch/> <ProbeMatch/>", "<ProbeMatch/>x", strings.Repeat("x", wirePacketMax+1)} {
		if _, ok := decodeWireReply([]byte(s)); ok {
			t.Fatal("accepted malformed reply")
		}
	}
	for _, s := range []string{
		"<Result>failed</Result><EncryptString>QUJD</EncryptString>",
		"<Result>success</Result>", "<EncryptString>QUJD</EncryptString>",
		"<Result>success</Result><EncryptString>abcd_!@#</EncryptString>",
	} {
		r, ok := decodeWireReply(wireTestReply("test", wireTestMAC, s))
		if !ok {
			t.Fatal("unexpected parse failure")
		}
		if _, err := r.challenge(); err == nil {
			t.Fatal("accepted malformed or failed challenge")
		}
	}
	for _, s := range []string{
		"<Question><ID>0</ID><mark>true</mark></Question>",
		"<Question><ID>16</ID><mark>false</mark></Question>",
		"<Question><ID>2</ID><mark>unknown</mark></Question>",
		"<Question><ID>2</ID></Question>",
		"<Question><ID>2</ID><mark>true</mark></Question><Question><ID>2</ID><mark>false</mark></Question>",
	} {
		r, ok := decodeWireReply(wireTestReply("test", wireTestMAC, "<QuestionList>"+s+"</QuestionList>"))
		if !ok {
			t.Fatal("unexpected parse failure")
		}
		if _, err := r.enabledIDs(); err == nil {
			t.Fatal("reported malformed questions as known")
		}
	}
	for _, s := range []string{"<QuestionList/>", "<QuestionList><Question><ID>7</ID><mark>false</mark></Question></QuestionList>"} {
		r, _ := decodeWireReply(wireTestReply("test", wireTestMAC, s))
		if ids, err := r.enabledIDs(); err != nil || ids == nil || len(ids) != 0 {
			t.Fatalf("expected known empty question list: %v %v", ids, err)
		}
	}
	if _, err := ReadSADPWire(context.Background(), nil, wireTestMAC, nil); err == nil {
		t.Fatal("silently selected a default interface")
	}
}

type wireTestPair struct {
	camera *net.UDPConn
	radio  *wireSocket
	nic    *net.Interface
	group  *net.UDPAddr
}

// Distinct ephemeral ports let camera and client coexist on the same host;
// all multicast traffic is restricted to loopback with TTL zero.
func newWireTestPair(t *testing.T) wireTestPair {
	t.Helper()
	nics, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var nic *net.Interface
	for i := range nics {
		if nics[i].Flags&net.FlagLoopback != 0 {
			nic = &nics[i]
			break
		}
	}
	if nic == nil {
		t.Fatal("no loopback interface")
	}
	group := &net.UDPAddr{IP: net.IPv4(239, 255, 79, 105)}
	camera, err := net.ListenMulticastUDP("udp4", nic, group)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { camera.Close() })
	radio, err := openWireSocket(nic, group)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { radio.Close() })
	if !radio.udp.LocalAddr().(*net.UDPAddr).IP.IsUnspecified() {
		t.Fatal("SADP receive socket must bind the wildcard IPv4 address")
	}
	for _, p := range []*ipv4.PacketConn{radio.PacketConn, ipv4.NewPacketConn(camera)} {
		if err := p.SetMulticastLoopback(true); err != nil {
			t.Fatal(err)
		}
		if err := p.SetMulticastTTL(0); err != nil {
			t.Fatal(err)
		}
	}
	camera.SetDeadline(time.Now().Add(3 * time.Second))
	return wireTestPair{camera, radio, nic, &net.UDPAddr{IP: group.IP, Port: camera.LocalAddr().(*net.UDPAddr).Port}}
}

type wireTestResult struct {
	r   SADPWireResult
	err error
}

func (pair wireTestPair) start(t *testing.T, ctx context.Context) (<-chan wireTestResult, map[string]string, *net.UDPAddr) {
	t.Helper()
	done := make(chan wireTestResult, 1)
	go func() {
		result, err := exchangeWire(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1), pair.group, wireTestMAC)
		done <- wireTestResult{result, err}
	}()
	ids := map[string]string{}
	validUUID := regexp.MustCompile("^[0-9A-F]{8}-[0-9A-F]{4}-4[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}$")
	var sender *net.UDPAddr
	for len(ids) < 2 {
		buf := make([]byte, 1024)
		n, addr, err := pair.camera.ReadFromUDP(buf)
		if err != nil {
			t.Fatal(err)
		}
		var q struct{ Uuid, MAC, Types string }
		if err := xml.Unmarshal(buf[:n], &q); err != nil {
			t.Fatal(err)
		}
		if !validUUID.MatchString(q.Uuid) || q.MAC != wireTestMAC || (q.Types != wireChallenge && q.Types != wireQuestions) || ids[q.Types] != "" {
			t.Fatal("request has incorrect identity, command or duplicate")
		}
		want := `<?xml version="1.0" encoding="utf-8"?><Probe><Uuid>` + q.Uuid + `</Uuid><MAC>` + wireTestMAC + `</MAC><Types>` + q.Types + `</Types></Probe>`
		if string(buf[:n]) != want {
			t.Fatal("request does not match capture format")
		}
		if !addr.IP.IsLoopback() {
			t.Fatalf("request used another interface: %s", addr)
		}
		ids[q.Types] = q.Uuid
		sender = addr
	}
	if ids[wireChallenge] == ids[wireQuestions] {
		t.Fatal("request ID reused")
	}
	return done, ids, sender
}

func TestWireBothDeliveryPathsAndDedup(t *testing.T) {
	pair := newWireTestPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done, ids, unicast := pair.start(t, ctx)
	multicast := &net.UDPAddr{IP: pair.group.IP, Port: unicast.Port}
	send := func(data []byte, dst *net.UDPAddr) {
		t.Helper()
		if _, err := pair.camera.WriteToUDP(data, dst); err != nil {
			t.Fatal(err)
		}
	}
	text := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x3, 0xff, 0xf0}, 44))
	const model = "DS-7816NB-K2"
	const serial = "DS-7816NB-K220261203CCD72346169"
	primary := "<Result>success</Result><EncryptString>" + text + "</EncryptString>" +
		"<DeviceDescription>" + model + "</DeviceDescription><DeviceSN>" + serial + "</DeviceSN>"
	// A failed response addressed to another request or MAC has no effect.
	send(wireTestReply("different", wireTestMAC, "<Result>failed</Result>"), unicast)
	send(wireTestReply(ids[wireChallenge], "aa-bb-cc-dd-ee-11", "<Result>failed</Result>"), unicast)
	send(wireTestReply("", wireTestMAC, "<Result>failed</Result>"), multicast)
	send(wireTestReply(ids[wireChallenge], "", "<Result>failed</Result>"), unicast)
	// First deliver the challenge via unicast. The duplicate over multicast,
	// and even a conflicting later status for that UUID, must not change the QR.
	reply := wireTestReply(strings.ToLower(ids[wireChallenge]), "AA:BB:CC:DD:EE:FF", primary)
	send(reply, unicast)
	send(reply, multicast)
	send(wireTestReply(ids[wireChallenge], wireTestMAC, "<Result>failed</Result>"), multicast)
	marks := "<QuestionList><Question><ID>15</ID><mark>true</mark></Question><Question><ID>1</ID><mark>true</mark></Question><Question><ID>1</ID><mark>true</mark></Question><Question><ID>2</ID><mark>false</mark></Question></QuestionList>"
	// The status is only sent to the multicast address.
	send(wireTestReply(ids[wireQuestions], wireTestMAC, marks), multicast)
	out := <-done
	wantQR := "https://support.hikvision.com/online?code=" + model + "**" + text + serial
	if out.err != nil || out.r.QRText != wantQR || out.r.Challenge != text || !out.r.QuestionsKnown || out.r.QuestionError != "" || !slices.Equal(out.r.EnabledQuestions, []int{1, 15}) {
		t.Fatalf("incorrect result, question status %t %v, err %v", out.r.QuestionsKnown, out.r.EnabledQuestions, out.err)
	}
}

func TestWireFailures(t *testing.T) {
	for _, tc := range []string{"timeout", "cancel", "challenge-failed", "questions-failed", "questions-timeout"} {
		t.Run(tc, func(t *testing.T) {
			pair := newWireTestPair(t)
			wait := 2 * time.Second
			if strings.Contains(tc, "timeout") {
				wait = 200 * time.Millisecond
			}
			ctx, cancel := context.WithTimeout(context.Background(), wait)
			defer cancel()
			done, ids, unicast := pair.start(t, ctx)
			send := func(command, value string) {
				t.Helper()
				if _, err := pair.camera.WriteToUDP(wireTestReply(ids[command], wireTestMAC, value), unicast); err != nil {
					t.Fatal(err)
				}
			}
			switch tc {
			case "cancel":
				cancel()
			case "challenge-failed":
				send(wireChallenge, "<Result>failed</Result>")
			case "questions-failed", "questions-timeout":
				if tc == "questions-failed" {
					send(wireQuestions, "<Result>failed</Result>")
				}
				send(wireChallenge, "<Result>success</Result><EncryptString>"+strings.Repeat("QUJD", 16)+"</EncryptString>")
			}
			out := <-done
			switch tc {
			case "timeout":
				if !errors.Is(out.err, context.DeadlineExceeded) || out.r.QRText != "" {
					t.Fatalf("timeout: %v", out.err)
				}
			case "cancel":
				if !errors.Is(out.err, context.Canceled) {
					t.Fatalf("cancel: %v", out.err)
				}
			case "challenge-failed":
				if out.err == nil || errors.Is(out.err, context.DeadlineExceeded) || out.r.QRText != "" {
					t.Fatalf("failure: %v", out.err)
				}
			default:
				if out.err != nil || out.r.QRText != strings.Repeat("QUJD", 16) || out.r.QuestionsKnown || out.r.QuestionError == "" {
					t.Fatalf("partial result: %#v %v", out.r, out.err)
				}
			}
		})
	}
}

func TestSADP400FileFormat(t *testing.T) {
	const suffix = "D62346169"
	for _, size := range []int{16, 33, 36, 38, 64} {
		serial := "A.:" + strings.Repeat("x", size-12) + suffix
		for _, challenge := range []string{strings.Repeat("QUJD", 16), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x5a}, 130)), strings.Repeat("QUJD", 512)} {
			file, err := BuildSADP400File(challenge, serial)
			if err != nil || file.Name != suffix+".xml" || !bytes.Equal(file.Data, []byte(challenge+serial)) {
				t.Fatalf("lengths %d/%d: %v", len(challenge), len(serial), err)
			}
		}
	}
	valid := strings.Repeat("QUJD", 16)
	for _, bad := range []string{valid[:15], valid + "9", strings.Repeat("A", 2049), valid[:40] + "\n" + valid[40:], valid + "\r", valid[:50] + " " + valid[51:], valid[:50] + "!" + valid[51:], valid + "===A"} {
		if _, err := BuildSADP400File(bad, strings.Repeat("A", 16)); err == nil {
			t.Fatal("accepted malformed challenge")
		}
		if _, err := (wireReply{Result: "success", Text: bad}).challenge(); err == nil {
			t.Fatal("QR accepted malformed challenge")
		}
	}
	for _, bad := range []string{strings.Repeat("A", 15), strings.Repeat("A", 65), "A B...." + suffix, "A\tB...." + suffix, "AA\x7f...." + suffix, "AA\u4e2d...." + suffix, strings.Repeat("A", 15) + "_", strings.Repeat("A", 15) + "\n"} {
		if _, err := BuildSADP400File(valid, bad); err == nil {
			t.Fatal("accepted malformed serial", bad)
		}
	}
}
func TestSADPEncryptedPassword(t *testing.T) {
	for _, session := range []string{
		"a1B2c3D4e5F6g7H8this-part-unused",
		"a1B2c3D4e5F6g7H8",
		"\xff\x00" + strings.Repeat("z", 19) + "\x00\x00",
		"a1B2c3D4e5F6g7H\x00",
	} {
		for _, password := range []string{"Demo1234", "AbCdEf0123456789"} {
			got, err := sadpEncryptedPassword([]byte(session), password)
			if err != nil {
				t.Fatal(err)
			}
			assertSADPCipher(t, got, []byte(session), password)
		}
	}
	if _, err := sadpEncryptedPassword([]byte("012345678901234"), "Demo1234"); err == nil {
		t.Fatal("accepted a session shorter than the AES key")
	}
}

func assertSADPCipher(t *testing.T, value string, session []byte, password string) {
	t.Helper()
	ciphertext, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(ciphertext) != 32 {
		t.Fatal("invalid wire ciphertext")
	}
	block, err := aes.NewCipher(session[:16])
	if err != nil {
		t.Fatal(err)
	}
	var plain [32]byte
	block.Decrypt(plain[:16], ciphertext[:16])
	block.Decrypt(plain[16:], ciphertext[16:])
	want := append(append([]byte{}, session[:16]...), []byte(password)...)
	want = append(want, make([]byte, 32-len(want))...)
	if !bytes.Equal(plain[:], want) {
		t.Fatal("unexpected SADP password packing")
	}
}

func TestSADPWireWriteRoundTrips(t *testing.T) {
	keys := make(map[string]bool)
	for _, tc := range []struct{ name, operation, replyMAC string }{
		{"reset", "reset", wireTestMAC},
		{"activate", "activate", wireTestMAC},
		{"reset-again", "reset", wireTestMAC},
		{"activate-without-mac", "activate", ""},
	} {
		operation := tc.operation
		t.Run(tc.name, func(t *testing.T) {
			pair := newWireTestPair(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			const password = "Local123!"
			code := ""
			if operation == "reset" {
				code = "A12bcD34"
			}
			done := make(chan error, 1)
			go func() {
				done <- exchangeSADPWrite(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1),
					pair.group, wireTestMAC, operation, password, code)
			}()
			type probe struct {
				UUID                       string `xml:"Uuid"`
				MAC, Types, Code, Password string
			}
			read := func() (probe, *net.UDPAddr) {
				t.Helper()
				buf := make([]byte, 4096)
				n, from, err := pair.camera.ReadFromUDP(buf)
				if err != nil {
					t.Fatal(err)
				}
				var q probe
				if err := xml.Unmarshal(buf[:n], &q); err != nil {
					t.Fatal(err)
				}
				return q, from
			}
			send := func(id, mac, fields string, to *net.UDPAddr) {
				t.Helper()
				if _, err := pair.camera.WriteToUDP(wireTestReply(id, mac, fields), to); err != nil {
					t.Fatal(err)
				}
			}
			key, from := read()
			if operation == "activate" {
				if key.Types != "inquiry" || key.MAC != "" {
					t.Fatalf("expected activation status inquiry, got %s", key.Types)
				}
				send(key.UUID, wireTestMAC, "<Types>inquiry</Types><Activated>false</Activated>", from)
				key, from = read()
			}
			if key.Types != "exchangecode" || key.MAC != wireTestMAC || key.Password != "" || keys[key.Code] {
				t.Fatal("expected a unique RSA key for this operation")
			}
			keys[key.Code] = true
			der, err := base64.StdEncoding.DecodeString(key.Code)
			if err != nil {
				t.Fatal(err)
			}
			public, err := x509.ParsePKCS1PublicKey(der)
			if err != nil || public.N.BitLen() != 1024 ||
				len(der) != 140 || len(key.Code) != 188 || !strings.HasPrefix(key.Code, "MIGJAoGB") {
				t.Fatal("expected a PKCS#1 RSA-1024 public key")
			}
			session := []byte("\xff\x00AbcDef7890ABCDEF\x00\x00")
			wrapped, err := rsa.EncryptPKCS1v15(rand.Reader, public, session)
			if err != nil {
				t.Fatal(err)
			}
			send("unrelated", tc.replyMAC, "<Result>failed</Result>", from)
			encoded := base64.StdEncoding.EncodeToString(wrapped)
			send(key.UUID, tc.replyMAC, "<Types>exchangecode</Types><Result>success</Result><Code> \n"+
				encoded[:64]+"\r\n"+encoded[64:]+" \t</Code>", from)
			write, from := read()
			if write.UUID == key.UUID || write.MAC != wireTestMAC || write.Types != operation || write.Code != code {
				t.Fatal("unexpected final write packet")
			}
			assertSADPCipher(t, write.Password, session, password)
			send(write.UUID, tc.replyMAC, "<Types>"+operation+"</Types><Result>success</Result>", from)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSADPActivationDoesNotWriteToActivatedDevice(t *testing.T) {
	pair := newWireTestPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- exchangeSADPWrite(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1),
			pair.group, wireTestMAC, "activate", "Demo123!", "")
	}()
	var probe struct {
		UUID  string `xml:"Uuid"`
		Types string
	}
	buf := make([]byte, 1024)
	n, from, err := pair.camera.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(buf[:n], &probe); err != nil || probe.Types != "inquiry" {
		t.Fatalf("expected inquiry: %+v, %v", probe, err)
	}
	if _, err := pair.camera.WriteToUDP(wireTestReply(probe.UUID, wireTestMAC, "<Activated>true</Activated>"), from); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "设备已激活") {
		t.Fatalf("activation was not rejected: %v", err)
	}
}

func TestSADPReceiptTextAndPacketLimit(t *testing.T) {
	serial := strings.Repeat("A", 27) + "D12345678"
	xmlText := "<?xml version=\"1.0\"?><Encrypted><Payload>AA&amp;X</Payload></Encrypted>\r\n"
	text, err := SADPReceiptText([]byte(xmlText), serial)
	if err != nil || text != xmlText {
		t.Fatalf("receipt format: %v", err)
	}
	var p struct{ Code, Types string }
	if err := xml.Unmarshal(wireProbe("uuid", wireTestMAC, "reset", "cipher", text), &p); err != nil || p.Code != xmlText || p.Types != "reset" {
		t.Fatalf("receipt was not isolated in Code: %v", err)
	}
	challenge := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 130))
	for _, invalid := range []string{challenge + serial, strings.Repeat("A", 68*1024),
		"<!DOCTYPE receipt [<!ENTITY foo 'bar'>]><receipt>&foo;</receipt>", "<Probe><Types>reset</Types></Probe>", ""} {
		if _, err := SADPReceiptText([]byte(invalid), serial); err == nil {
			t.Fatal("invalid or oversized receipt accepted")
		}
	}
}

func TestSADPReceiptSessionReportsDeviceResult(t *testing.T) {
	const receipt = "<Encrypt>Sample&amp;Data</Encrypt>"
	const serial = "AAAAAAAAAAAAAAAAAAAAAAAAAAAD12345678"
	for _, tc := range []struct {
		result string
		err    error
		detail string
	}{
		{"success", nil, ""},
		{"failed", ErrSADPReceiptRejected, "failed"},
		{"riskPassword", ErrSADPReceiptRejected, "密码强度不足"},
		{"", ErrSADPReceiptUnconfirmed, "未提供有效的 <Result>"},
		{"Pending-Firmware-7", ErrSADPReceiptUnconfirmed, "Pending-Firmware-7"},
		{"no-packet", ErrSADPReceiptUnconfirmed, "超时未收到设备回包"},
	} {
		pair := newWireTestPair(t)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done := make(chan error, 1)
		go func() {
			done <- exchangeSADPSession(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1),
				pair.group, wireTestMAC, "reset", "Local123!", receipt, serial, false)
		}()
		read := func(want string) (string, string, *net.UDPAddr) {
			t.Helper()
			var buf [4096]byte
			n, from, err := pair.camera.ReadFromUDP(buf[:])
			if err != nil {
				t.Fatal(err)
			}
			var q struct {
				UUID        string `xml:"Uuid"`
				Types, Code string
			}
			if err := xml.Unmarshal(buf[:n], &q); err != nil || q.Types != want {
				t.Fatalf("expected %s, got %s: %v", want, q.Types, err)
			}
			return q.UUID, q.Code, from
		}
		send := func(id string, fields string, from *net.UDPAddr) {
			t.Helper()
			if _, err := pair.camera.WriteToUDP(wireTestReply(id, wireTestMAC, fields), from); err != nil {
				t.Fatal(err)
			}
		}
		id, _, from := read("inquiry")
		send(id, "<Types>inquiry</Types><DeviceSN>"+serial+"</DeviceSN>", from)
		id, code, from := read("exchangecode")
		der, err := base64.StdEncoding.DecodeString(code)
		if err != nil {
			t.Fatal(err)
		}
		key, err := x509.ParsePKCS1PublicKey(der)
		if err != nil {
			t.Fatal(err)
		}
		wrapped, err := rsa.EncryptPKCS1v15(rand.Reader, key, []byte("AbcDef7890ABCDEFthis-part-unused"))
		if err != nil {
			t.Fatal(err)
		}
		send(id, "<Result>success</Result><Code>"+base64.StdEncoding.EncodeToString(wrapped)+"</Code>", from)
		id, code, from = read("reset")
		if code != receipt {
			t.Fatal("receipt is not intact")
		}
		if tc.result != "no-packet" {
			send(id, "<Result>"+tc.result+"</Result>", from)
		}
		if err := <-done; !errors.Is(err, tc.err) || (tc.detail != "" && !strings.Contains(err.Error(), tc.detail)) {
			t.Fatalf("outcome %q: %v, want %v with %q", tc.result, err, tc.err, tc.detail)
		}
		if err := pair.camera.SetReadDeadline(time.Now().Add(25 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		var buf [1024]byte
		_, _, err = pair.camera.ReadFromUDP(buf[:])
		var timeout net.Error
		if !errors.As(err, &timeout) || !timeout.Timeout() {
			t.Fatalf("unexpected second send: %v", err)
		}
		cancel()
	}
}

func TestSADPReadFallbackOrder(t *testing.T) {
	for _, scenario := range []struct{ primaryDenied, goThird bool }{{true, false}, {false, false}, {true, true}} {
		pair := newWireTestPair(t)
		_ = pair.camera.SetDeadline(time.Now().Add(5 * time.Second))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		done := make(chan wireTestResult, 1)
		go func() {
			r, err := readWireWithFallback(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1), pair.group, wireTestMAC)
			done <- wireTestResult{r, err}
		}()
		next := func(want string) (string, *net.UDPAddr) {
			t.Helper()
			var buf [2048]byte
			var req struct {
				UUID  string `xml:"Uuid"`
				Types string
			}
			n, from, err := pair.camera.ReadFromUDP(buf[:])
			if err != nil {
				t.Fatal(err)
			}
			if err := xml.Unmarshal(buf[:n], &req); err != nil || req.Types != want {
				t.Fatalf("wanted %s; got %s, %v", want, req.Types, err)
			}
			return req.UUID, from
		}
		id, from := next(wireChallenge)
		questionID, questionFrom := next(wireQuestions)
		if _, err := pair.camera.WriteToUDP(wireTestReply(questionID, wireTestMAC,
			"<Result>success</Result><QuestionList/>"), questionFrom); err != nil {
			t.Fatal(err)
		}
		if scenario.primaryDenied {
			if _, err := pair.camera.WriteToUDP(wireTestReply(id, wireTestMAC, "<Result>failed</Result>"), from); err != nil {
				t.Fatal(err)
			}
		}
		if !scenario.primaryDenied {
			retryID, _ := next(wireChallenge)
			if retryID != id {
				t.Fatal("retry changed the primary UUID")
			}
		}
		fallbackID, from := next(wireGetCode)
		if fallbackID == id {
			t.Fatal("getcode reused the challenge UUID")
		}
		const code = "CAAAAAAAAAAAAAAAAAAAAAAA"
		response := "<Code>" + code + "</Code><DeviceDescription>DS-K1T6QT-F71AM</DeviceDescription>"
		if scenario.goThird {
			if _, err := pair.camera.WriteToUDP(wireTestReply(fallbackID, wireTestMAC, "<Result>failed</Result>"), from); err != nil {
				t.Fatal(err)
			}
			fallbackID, from = next(wireGetQR)
			response = "<Types>GetQRcodes</Types><QRCodes>" + code + "</QRCodes>"
		}
		if _, err := pair.camera.WriteToUDP(wireTestReply(fallbackID, wireTestMAC, response), from); err != nil {
			t.Fatal(err)
		}
		out := <-done
		want := code
		if !scenario.goThird {
			want = "https://support.hikvision.com/online?code=B:DS-K1T6QT-F71AM**" + code
		}
		if out.err != nil || out.r.QRText != want || out.r.Challenge != code || !out.r.QuestionsKnown {
			t.Fatalf("unexpected fallback: %+v", out)
		}
		_ = pair.camera.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		var tail [2048]byte
		if _, _, err := pair.camera.ReadFromUDP(tail[:]); err == nil {
			t.Fatal("unexpected additional request")
		}
	}
}

func TestSADPFormalReceiptClassification(t *testing.T) {
	const serial = "DS-K1T6QT-F71AM20250318A12345678"
	var receipt = strings.Repeat("m25r", 43)
	for _, fixture := range []struct{ body, format string }{
		{receipt, "hikvision-receipt"},
		{"<Encrypt>sample</Encrypt>", "experimental"},
		{receipt + "\n", "experimental"},
	} {
		format, err := SADPReceiptFormat([]byte(fixture.body), serial)
		if err != nil || format != fixture.format {
			t.Fatal(format, err)
		}
	}
	for _, raw := range []string{strings.Repeat("QUJD", 6) + serial, "<Encrypt/>", receipt + "\n"} {
		if err := WriteSADPPlainReceipt(context.Background(), nil, "", nil, serial, "Sample123!", []byte(raw)); err == nil {
			t.Fatal("formal path accepted invalid material")
		}
	}
}

func readSADPRetry(t *testing.T, pair wireTestPair, expected string) *net.UDPAddr {
	t.Helper()
	var b [1024]byte
	n, from, err := pair.camera.ReadFromUDP(b[:])
	if err != nil {
		t.Fatal(err)
	}
	want := `<?xml version="1.0" encoding="utf-8"?><Probe><Uuid>` + expected +
		`</Uuid><MAC>` + wireTestMAC + `</MAC><Types>getencryptstring</Types></Probe>`
	if string(b[:n]) != want {
		t.Fatal("retry did not repeat the exact original packet")
	}
	return from
}

func TestSADPReadRecoversFromFirstPacketLoss(t *testing.T) {
	pair := newWireTestPair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done, ids, from := pair.start(t, ctx)
	if _, err := pair.camera.WriteToUDP(wireTestReply(ids[wireQuestions], wireTestMAC,
		"<Result>success</Result><QuestionList/>"), from); err != nil {
		t.Fatal(err)
	}
	from = readSADPRetry(t, pair, ids[wireChallenge])
	original := strings.Repeat("QUJD", 44)
	if _, err := pair.camera.WriteToUDP(wireTestReply(ids[wireChallenge], wireTestMAC,
		"<Result>success</Result><EncryptString>"+original+"</EncryptString><DeviceDescription>DS-7608NI</DeviceDescription>"), from); err != nil {
		t.Fatal(err)
	}
	out := <-done
	if out.err != nil || out.r.QRText != original || out.r.Challenge != original ||
		out.r.RequestType != wireChallenge || !out.r.QuestionsKnown {
		t.Fatalf("retry: %+v", out)
	}
	_ = pair.camera.SetReadDeadline(time.Now().Add(120 * time.Millisecond))
	var tail [1024]byte
	if _, _, err := pair.camera.ReadFromUDP(tail[:]); err == nil {
		t.Fatal("received an extra request")
	}
}

type bridgedWireSocket struct{ *wireSocket }

func (s bridgedWireSocket) readWire(buf []byte) (int, int, error) {
	n, index, err := s.wireSocket.readWire(buf)
	return n, index + 100, err
}

func TestWireRoundTripRetransmitsTheSamePacket(t *testing.T) {
	for _, command := range []string{"inquiry", "exchangecode", "reset", "activate"} {
		t.Run(command, func(t *testing.T) {
			pair := newWireTestPair(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3500*time.Millisecond)
			defer cancel()
			type outcome struct {
				reply wireReply
				err   error
			}
			done := make(chan outcome, 1)
			go func() {
				reply, err := wireRoundTrip(ctx, bridgedWireSocket{pair.radio}, pair.nic.Index, net.IPv4(127, 0, 0, 1), pair.group, wireTestMAC, command, "", "", true)
				done <- outcome{reply, err}
			}()
			buf := make([]byte, 2048)
			n, from, err := pair.camera.ReadFromUDP(buf)
			if err != nil {
				t.Fatal(err)
			}
			packet := bytes.Clone(buf[:n])
			var request struct {
				UUID  string `xml:"Uuid"`
				Types string
			}
			if err := xml.Unmarshal(packet, &request); err != nil || request.UUID == "" || request.Types != command {
				t.Fatal(request, err)
			}
			if command == "reset" || command == "activate" {
				// The socket can receive its own multicast request.
				if _, err := pair.camera.WriteToUDP(packet, from); err != nil {
					t.Fatal(err)
				}
			}
			n, _, err = pair.camera.ReadFromUDP(buf)
			if err != nil || !bytes.Equal(packet, buf[:n]) {
				t.Fatalf("retry changed the original datagram: %v", err)
			}
			for _, reply := range [][]byte{
				wireTestReply("wrong-uuid", wireTestMAC, "<Result>failed</Result>"),
				wireTestReply(request.UUID, "aa-bb-cc-dd-ee-11", "<Result>failed</Result>"),
				wireTestReply(request.UUID, wireTestMAC, "<Types>other</Types><Result>failed</Result>"),
				wireTestReply(request.UUID, "", "<Types>"+command+"</Types><Result>success</Result>"),
			} {
				if _, err := pair.camera.WriteToUDP(reply, from); err != nil {
					t.Fatal(err)
				}
			}
			if out := <-done; out.err != nil || out.reply.Result != "success" {
				t.Fatal(out)
			}
			_ = pair.camera.SetReadDeadline(time.Now().Add(60 * time.Millisecond))
			if _, _, err := pair.camera.ReadFromUDP(buf); err == nil {
				t.Fatal("unexpected third request")
			}
		})
	}
}

func TestWireRoundTripDoesNotResendWriteAfterAnyReply(t *testing.T) {
	for _, command := range []string{"reset", "activate"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			pair := newWireTestPair(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			done := make(chan error, 1)
			go func() {
				_, err := wireRoundTrip(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1), pair.group, wireTestMAC, command, "cipher", "", true)
				done <- err
			}()
			var buf [4096]byte
			n, from, err := pair.camera.ReadFromUDP(buf[:])
			if err != nil {
				t.Fatal(err)
			}
			var probe struct{ Uuid string }
			if err := xml.Unmarshal(buf[:n], &probe); err != nil || probe.Uuid == "" {
				t.Fatal("expected request UUID", err)
			}
			if _, err := pair.camera.WriteToUDP(wireTestReply("another-uuid", "", "<Result>success</Result>"), from); err != nil {
				t.Fatal(err)
			}
			if err := pair.camera.SetReadDeadline(time.Now().Add(sadpWriteRetryAfter + 120*time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if _, _, err := pair.camera.ReadFromUDP(buf[:]); !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("write was resent after unrelated traffic: %v", err)
			}
			if _, err := pair.camera.WriteToUDP(wireTestReply(probe.Uuid, "", "<Result>success</Result>"), from); err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal("late matching reply was discarded", err)
			}
		})
	}
}

type silentWriteSocket struct {
	deadline time.Time
	reads    []time.Time
	packets  [][]byte
	retryErr error
}

func (s *silentWriteSocket) SetDeadline(deadline time.Time) error {
	s.deadline = deadline
	return nil
}

func (s *silentWriteSocket) SetReadDeadline(deadline time.Time) error {
	s.reads = append(s.reads, deadline)
	return nil
}

func (s *silentWriteSocket) WriteTo(packet []byte, _ *ipv4.ControlMessage, _ net.Addr) (int, error) {
	s.packets = append(s.packets, bytes.Clone(packet))
	if len(s.packets) == 2 && s.retryErr != nil {
		return 0, s.retryErr
	}
	return len(packet), nil
}

func (*silentWriteSocket) readWire([]byte) (int, int, error) {
	return 0, 0, os.ErrDeadlineExceeded
}

func TestWireRoundTripWriteDeadlinesAndRetryError(t *testing.T) {
	retryErr := errors.New("fixture retransmission failure")
	for _, command := range []string{"reset", "activate"} {
		socket := &silentWriteSocket{retryErr: retryErr}
		before := time.Now()
		_, err := wireRoundTrip(context.Background(), socket, 1, net.IPv4(127, 0, 0, 1), sadpWireGroup(), wireTestMAC, command, "cipher", "code", true)
		after := time.Now()
		if !errors.Is(err, os.ErrDeadlineExceeded) || !errors.Is(err, retryErr) {
			t.Fatalf("%s: lost receive or retransmission cause: %v", command, err)
		}
		if socket.deadline.Before(before.Add(7*time.Second)) || socket.deadline.After(after.Add(7*time.Second)) ||
			len(socket.reads) != 2 || !socket.reads[0].Equal(socket.deadline.Add(-5*time.Second)) || !socket.reads[1].Equal(socket.deadline) {
			t.Fatalf("%s: expected 2-second retry and 7-second total deadline", command)
		}
		if len(socket.packets) != 2 || !bytes.Equal(socket.packets[0], socket.packets[1]) {
			t.Fatalf("%s: expected exactly two byte-identical datagrams", command)
		}
	}
}

func TestDecodeSADPSessionFailureReasons(t *testing.T) {
	private, err := newSADPExchangeKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ code, want string }{
		{"AAAA", "Base64 密钥长度异常"},
		{strings.Repeat("?", base64.StdEncoding.EncodedLen(private.Size())), "Base64 密钥格式无效"},
		{base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xff}, 128)), "RSA 解密"},
	} {
		if _, err := decodeSADPSession(private, " \n"+tc.code+" \t"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("expected %s, got %v", tc.want, err)
		}
	}
	if _, err := sadpEncryptedPassword([]byte("too short"), "Demo1234"); err == nil || !strings.Contains(err.Error(), "不足 16 字节") {
		t.Fatal(err)
	}
}
