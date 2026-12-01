package fieldserv

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestNTPClockAndOrigin(t *testing.T) {
	s := fixture(t, "ntp")
	c, e := net.DialTimeout("udp", s.State().Address, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	var query [48]byte
	query[0] = 4<<3 | 3
	ntpTimestamp(query[40:], time.Now())
	if _, e = c.Write(query[:]); e != nil {
		t.Fatal(e)
	}
	var reply [49]byte
	n, e := c.Read(reply[:])
	if e != nil || n != 48 {
		t.Fatal(n, e)
	}
	if reply[0] != 4<<3|4 || reply[1] == 0 || reply[1] > 15 || !bytes.Equal(reply[24:32], query[40:]) {
		t.Fatal(reply)
	}
	seconds := int64(binary.BigEndian.Uint32(reply[40:])) - 2208988800
	if d := time.Since(time.Unix(seconds, 0)); d < 0 || d >= 3*time.Second {
		t.Fatal(d)
	}
	deadline := time.Now().Add(time.Second)
	for len(s.State().Logs) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(s.State().Logs) != 1 {
		t.Fatal("missing request log")
	}
	now := time.Now()
	for _, bad := range [][]byte{nil, query[:47], append(query[:], 0), make([]byte, 48), reply[:48]} {
		if _, ok := ntpReply(bad, now, now, now); ok {
			t.Fatal("accepted invalid NTP request")
		}
	}
}
func TestCustomInvitationPath(t *testing.T) {
	for _, bad := range []string{"/", "..", "/a/b", "%2f", "a?b", "a#b", "a\\b", "abcdefghijklmnopq", "files", "//other.host"} {
		if _, e := shortCode(bad); e == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, good := range []string{"/1", "/fw", "app", "a-b_c", "abcdefghijklmnop"} {
		s, e := shortCode(good)
		if e != nil || s != strings.TrimPrefix(good, "/") {
			t.Fatal(good, s, e)
		}
	}
	if code, e := shortCode(""); e != nil || !regexp.MustCompile("^[0-9]{4}$").MatchString(code) {
		t.Fatal(code, e)
	}
	s, e := Start(context.Background(), Config{Kind: "http", Listen: "127.0.0.1:0", Root: t.TempDir(), Code: "/fw", SingleClient: true})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	link, _ := url.Parse(s.State().URL)
	if link.Path != "/fw" {
		t.Fatal(link)
	}
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 2 * time.Second}
	for _, trial := range []struct {
		path string
		want int
	}{{"/wrong", 404}, {"/fw", 200}, {"/fw", 404}, {"/files/%2e%2e/private", 404}} {
		resp, e := client.Get("http://" + link.Host + trial.path)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != trial.want {
			t.Fatal(trial, resp.StatusCode)
		}
	}
}
func TestTranslatedLoopLog(t *testing.T) {
	s := fixture(t, "syslog")
	c, e := net.Dial("udp", s.State().Address)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	_, e = c.Write([]byte("<14>MFLPVLANALARM"))
	if e != nil {
		t.Fatal(e)
	}
	until := time.Now().Add(time.Second)
	for len(s.State().Logs) == 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	rows := s.State().Logs
	if len(rows) != 1 || rows[0].Level != "Error" || !strings.Contains(rows[0].Text, "多个接口") {
		t.Fatal(rows)
	}
}
func TestGatewayChangeEvidence(t *testing.T) {
	seen := gatewaySeen{}
	ips := []string{"10.0.0.1"}
	sample := func(mac string) []gatewayChange {
		return seen.observe(ips, map[string]string{ips[0]: mac, "10.0.0.2": "10:11:22:33:44:55"})
	}
	if len(sample("")) != 0 || len(sample("00:00:00:00:00:00")) != 0 {
		t.Fatal("invalid cache entry")
	}
	a, b := "10:11:22:33:44:50", "10:11:22:33:44:51"
	if rows := sample(a); len(rows) != 1 || rows[0].level != "Info" {
		t.Fatal(rows)
	}
	if len(sample(a)) != 0 || len(sample("")) != 0 {
		t.Fatal("duplicate or missing entry")
	}
	rows := sample(b)
	if len(rows) != 1 || rows[0].level != "Error" || !strings.Contains(rows[0].detail, a) || !strings.Contains(rows[0].detail, b) {
		t.Fatal(rows)
	}
}

func TestNTPBindConflictClassification(t *testing.T) {
	for _, err := range []error{syscall.EADDRINUSE, syscall.EACCES, syscall.Errno(10013), syscall.Errno(10048)} {
		if !ntpPortUnavailable(&net.OpError{Op: "listen", Err: err}) {
			t.Fatal(err)
		}
	}
	if ntpPortUnavailable(syscall.EINVAL) {
		t.Fatal("unrelated error classified as occupied")
	}
}
