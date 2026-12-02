package fieldserv

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T, kind string) *Service {
	t.Helper()
	d := t.TempDir()
	if e := os.WriteFile(filepath.Join(d, "tool.bin"), []byte(strings.Repeat("Z", 512)), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Start(context.Background(), Config{Kind: kind, Listen: "127.0.0.1:0", Root: d})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(s.Close)
	return s
}
func TestPinnedRoot(t *testing.T) {
	d := t.TempDir()
	r, e := openRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer r.dir.Close()
	out := t.TempDir()
	os.WriteFile(filepath.Join(out, "secret"), []byte("private"), 0600)
	for _, v := range []string{"../secret", "/secret", "a/../secret", "C:/test", "a\\b", "a:b", "//host/root"} {
		if f, e := r.open(v); e == nil {
			f.Close()
			t.Fatal("invalid path", v)
		}
	}
	if e = os.Symlink(out, filepath.Join(d, "linked")); e != nil {
		t.Log("symlink unavailable:", e)
	} else if f, e := r.open("linked/secret"); e == nil {
		f.Close()
		t.Fatal("crossed symlink")
	}
}
func TestHTTPInvite(t *testing.T) {
	s := fixture(t, "http")
	v := s.State()
	base := "http://" + v.Address
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar, Timeout: 3 * time.Second}
	get := func(url string, want int) string {
		t.Helper()
		r, e := client.Get(url)
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode != want {
			t.Fatalf("%d expected %d: %s", r.StatusCode, want, b)
		}
		return string(b)
	}
	get(base+"/files/tool.bin", 404)
	get(base+"/invite/wrong", 404)
	if list := get(v.URL, 200); !strings.Contains(list, "tool.bin") {
		t.Fatal("missing listing", list)
	}
	if b := get(base+"/files/tool.bin", 200); len(b) != 512 {
		t.Fatal(len(b))
	}
	// A second browser can claim the same link and download independently.
	jar, _ = cookiejar.New(nil)
	client.Jar = jar
	get(base+"/files/tool.bin", 404)
	get(v.URL, 200)
	if b := get(base+"/files/tool.bin", 200); len(b) != 512 {
		t.Fatal(len(b))
	}
	// The client may finish reading the final byte before the handler records its download.
	deadline := time.Now().Add(2 * time.Second)
	state := s.State()
	for state.Downloads < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		state = s.State()
	}
	if state.Downloads != 2 || state.URL != v.URL {
		t.Fatal(state)
	}
	get(base+"/files/%2e%2e/secret", 404)
	r, e := client.Post(base+"/files/tool.bin", "text/plain", strings.NewReader("x"))
	if e != nil {
		t.Fatal(e)
	}
	r.Body.Close()
	if r.StatusCode != 405 {
		t.Fatal(r.StatusCode)
	}
}
func TestUDPReadOnlyTransfer(t *testing.T) {
	s := fixture(t, "tftp")
	addr, _ := net.ResolveUDPAddr("udp", s.State().Address)
	c, e := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1")})
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	send := func(op byte, name string) {
		p := append([]byte{0, op}, []byte(name+"\x00octet\x00")...)
		c.WriteToUDP(p, addr)
	}
	buf := make([]byte, 600)
	for _, x := range []struct {
		op byte
		n  string
	}{{2, "tool.bin"}, {1, "../other"}} {
		send(x.op, x.n)
		n, _, e := c.ReadFromUDP(buf)
		if e != nil || n < 4 || buf[1] != 5 {
			t.Fatal(n, e)
		}
	}
	send(1, "tool.bin")
	for block := 1; block <= 2; block++ {
		n, peer, e := c.ReadFromUDP(buf)
		if e != nil || n < 4 || buf[1] != 3 || int(binary.BigEndian.Uint16(buf[2:])) != block {
			t.Fatal(n, e, string(buf[:max(n, 0)]))
		}
		if (block == 1 && n != 516) || (block == 2 && n != 4) {
			t.Fatal(n)
		}
		c.WriteToUDP([]byte{0, 4, 0, byte(block)}, peer)
	}
	end := time.Now().Add(time.Second)
	for s.State().Downloads != 1 && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	if s.State().Downloads != 1 {
		t.Fatal("not counted")
	}
	send(1, "tool.bin")
	s.Close()
}
func TestSyslogLevels(t *testing.T) {
	s := fixture(t, "syslog")
	c, e := net.Dial("udp", s.State().Address)
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	for _, msg := range []string{"<11>link down", "<12>retry", "<14>ready"} {
		c.Write([]byte(msg))
	}
	end := time.Now().Add(2 * time.Second)
	for len(s.State().Logs) < 3 && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	logs := s.State().Logs
	if len(logs) != 3 || logs[0].Level != "Error" || logs[1].Level != "Warn" || logs[2].Level != "Info" || !strings.Contains(Text(logs), "link down") {
		t.Fatal(logs)
	}
	for i := 0; i < 600; i++ {
		s.log("Info", "", "x", false)
	}
	if len(s.State().Logs) != 500 {
		t.Fatal("unbounded ring")
	}
}
