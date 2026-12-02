package fieldserv

import (
	"io"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestShareOnlySelectedBytesExpiryAndRevocation(t *testing.T) {
	svc := new(Service)
	defer svc.Close()
	link := netip.MustParsePrefix("127.0.0.1/8") // handler on the test loopback only
	for _, name := range []string{"../private", "/etc/passwd", "a\\b", "x\r\ny", "."} {
		if _, e := svc.File(name, strings.NewReader("x")); e == nil {
			t.Fatal(name)
		}
	}
	if _, e := svc.File("巡检记录.txt", strings.NewReader("one-file")); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.StartShare(link, 80, 1); e == nil {
		t.Fatal("privileged port accepted")
	}
	state, e := svc.StartShare(link, 0, 1)
	if e != nil {
		t.Fatal(e)
	}
	info, e := url.Parse(state.URL)
	if e != nil || !regexp.MustCompile(`^/[0-9]{4}$`).MatchString(info.Path) {
		t.Fatal(state.URL, e)
	}
	if _, e = svc.File("another", strings.NewReader("not-shared")); e == nil {
		t.Fatal("replaced live file")
	}
	client := http.Client{Timeout: 2 * time.Second}
	resp, e := client.Get(state.URL)
	if e != nil {
		t.Fatal(e)
	}
	b, e := io.ReadAll(resp.Body)
	resp.Body.Close()
	_, m, _ := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if e != nil || resp.StatusCode != 200 || string(b) != "one-file" || m["filename"] != "巡检记录.txt" {
		t.Fatal(resp.StatusCode, string(b), m, e)
	}
	for _, path := range []string{"/", "/download", "/etc/passwd", "/download/..%2fprivate", "/api/project"} {
		u := info.Scheme + "://" + info.Host + path
		res, e := client.Get(u)
		if e != nil {
			t.Fatal(e)
		}
		res.Body.Close()
		if res.StatusCode != 404 {
			t.Fatal(path, res.StatusCode)
		}
	}
	res, e := client.Post(state.URL, "text/plain", strings.NewReader("overwrite"))
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 405 {
		t.Fatal(res.StatusCode)
	}
	svc.StopShare()
	if svc.Status().Running || svc.Status().Name != "" {
		t.Fatal("state retained")
	}
	if resp, e = client.Get(state.URL); e == nil {
		resp.Body.Close()
		t.Fatal("revoked URL still works")
	}
	_, _ = svc.File("empty", strings.NewReader(""))
	next, e := svc.StartShare(link, 0, 1)
	if e != nil || next.URL == state.URL {
		t.Fatal(next, e)
	}
	svc.mu.Lock()
	svc.timer.Reset(time.Millisecond)
	svc.mu.Unlock()
	end := time.Now().Add(time.Second)
	for svc.Status().Running && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	if svc.Status().Running {
		t.Fatal("expiry")
	}
}

func TestCustomShortPath(t *testing.T) {
	svc := new(Service)
	defer svc.Close()
	if _, err := svc.File("sample.txt", strings.NewReader("abc")); err != nil {
		t.Fatal(err)
	}
	scope := netip.MustParsePrefix("127.0.0.1/8")
	for _, code := range []string{"a/b", "../", "..", "%2e%2e", "a?b", "a b", "//1", "/"} {
		if _, err := svc.StartShareAt(scope, 0, 1, code); err == nil {
			t.Fatalf("accepted %q", code)
		}
	}
	state, err := svc.StartShareAt(scope, 0, 1, "/fw")
	if err != nil || !strings.HasSuffix(state.URL, "/fw") {
		t.Fatal(state, err)
	}
	get := &http.Client{Timeout: time.Second}
	for _, target := range []struct {
		path   string
		status int
	}{{"/fw", 200}, {"/%66w", 404}, {"/fw/../fw", 404}, {"/fw?x=1", 404}} {
		res, err := get.Get(strings.TrimSuffix(state.URL, "/fw") + target.path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != target.status {
			t.Errorf("%s: %d", target.path, res.StatusCode)
		}
	}
}

func TestShareMultipleAndSingleUse(t *testing.T) {
	for _, once := range []bool{false, true} {
		s := new(Service)
		p := netip.MustParsePrefix("127.0.0.1/8")
		if _, err := s.File("one.txt", strings.NewReader("payload")); err != nil {
			t.Fatal(err)
		}
		state, err := s.StartShareAt(p, 0, 1, "fw", once)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Timeout: time.Second}
		head, err := client.Head(state.URL)
		if err != nil {
			t.Fatal(err)
		}
		head.Body.Close()
		if head.StatusCode != 200 {
			t.Fatal(head.StatusCode)
		}
		for i := 0; i < 2; i++ {
			res, err := client.Get(state.URL)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			want := 200
			if once && i > 0 {
				want = 410
			}
			if res.StatusCode != want || want == 200 && string(body) != "payload" {
				t.Fatalf("once=%t: %d %q", once, res.StatusCode, body)
			}
		}
		s.Close()
	}
}
