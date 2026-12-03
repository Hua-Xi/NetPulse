// SPDX-License-Identifier: GPL-3.0-only

package cctvprov

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"io"
	"net"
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
	const model = "DS-2CD3T46WD-I3"
	const serial = "DS-2CD3T46WD-I320261203CCD62346169"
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

func TestWire400DocumentAndZIP(t *testing.T) {
	first := Request400{Serial: strings.Repeat("X", 27) + "D62346169", Challenge: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{61}, 132))}
	second := Request400{Serial: strings.Repeat("Y", 27) + "D62346170", Challenge: strings.Repeat("A", 176)}
	name, body, err := Export400([]Request400{first}, false)
	if err != nil || name != "D62346169.xml" || len(body) != 212 || string(body) != first.Challenge+first.Serial {
		t.Fatal("申请文件字节或文件名不正确", name, len(body), err)
	}
	_, blob, err := Export400([]Request400{first, second}, true)
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(blob), int64(len(blob)))
	if err != nil || len(z.File) != 2 {
		t.Fatal("ZIP 无效", err)
	}
	for i, want := range []Request400{first, second} {
		f := z.File[i]
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(r)
		r.Close()
		if err != nil || f.Name != want.Serial[27:]+".xml" || string(got) != want.Challenge+want.Serial {
			t.Fatalf("ZIP 条目 %d 错误", i)
		}
	}
	for _, bad := range []Request400{
		{Serial: first.Serial[len(first.Serial)-15:], Challenge: first.Challenge},
		{Serial: first.Serial[:35] + "/", Challenge: first.Challenge},
		{Serial: "\n" + first.Serial[1:], Challenge: first.Challenge},
		{Serial: first.Serial, Challenge: strings.Repeat("!", 176)},
		{Serial: first.Serial, Challenge: first.Challenge[1:] + "!"},
	} {
		if _, _, err = Export400([]Request400{bad}, false); err == nil {
			t.Fatal("接受了错误格式")
		}
	}
	collision := second
	collision.Serial = strings.Repeat("Z", 27) + "d62346169"
	items := []Request400{first, second, collision}
	_, data, err := Export400(items, true)
	if err != nil {
		t.Fatal(err)
	}
	z, err = zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 3 {
		t.Fatal("unexpected archive", err)
	}
	for i, f := range z.File {
		item := items[i]
		wantName := item.Serial[27:] + ".xml"
		if i != 1 {
			wantName = item.Serial + "/" + wantName
		}
		if f.Name != wantName {
			t.Fatal(f.Name, wantName)
		}
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r)
		r.Close()
		if err != nil || string(body) != item.Challenge+item.Serial {
			t.Fatal("altered payload")
		}
	}
	if _, b, err := Export400([]Request400{first, first}, true); err == nil || len(b) != 0 {
		t.Fatal("duplicate serial accepted")
	}
}

func TestSADPReadFallbackOrder(t *testing.T) {
	for _, scenario := range []struct{ primaryDenied, goThird bool }{{true, false}, {false, false}, {true, true}} {
		pair := newWireTestPair(t)
		_ = pair.camera.SetDeadline(time.Now().Add(5 * time.Second))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		done := make(chan wireTestResult, 1)
		c := &resetTestCamera{wireTestPair: pair, ids: map[string]bool{}}
		go func() {
			r, err := readWireWithFallback(ctx, pair.radio, pair.nic.Index, net.IPv4(127, 0, 0, 1), pair.group, wireTestMAC)
			done <- wireTestResult{r, err}
		}()
		q, from := c.next(t, wireChallenge)
		question, questionFrom := c.next(t, wireQuestions)
		c.send(t, question.Uuid, wireTestMAC, "<Result>success</Result><QuestionList/>", questionFrom)
		if scenario.primaryDenied {
			c.send(t, q.Uuid, wireTestMAC, "<Result>failed</Result>", from)
		}
		if !scenario.primaryDenied {
			readSADPRetry(t, pair, q.Uuid)
		}
		q, from = c.next(t, wireGetCode)
		const code = "CAAAAAAAAAAAAAAAAAAAAAAA"
		if scenario.goThird {
			c.send(t, q.Uuid, wireTestMAC, "<Result>failed</Result>", from)
			q, from = c.next(t, wireGetQR)
			c.send(t, q.Uuid, wireTestMAC, "<Types>GetQRcodes</Types><QrCodes>"+code+"</QrCodes>", from)
		} else {
			c.send(t, q.Uuid, wireTestMAC, "<Result>success</Result><Code>"+code+"</Code><DeviceDescription>DS-K1T6QT-F71AM</DeviceDescription>", from)
		}
		out := <-done
		want := code
		if !scenario.goThird {
			want = "https://support.hikvision.com/online?code=B:DS-K1T6QT-F71AM**" + code
		}
		if out.err != nil || out.r.QRText != want || out.r.Challenge != code || !out.r.QuestionsKnown {
			t.Fatalf("unexpected fallback: %+v", out)
		}
		c.assertQuiet(t)
		cancel()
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
