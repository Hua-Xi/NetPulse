package cctvprov

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStickyPerDeviceAuth(t *testing.T) {
	ctx := context.Background()
	const ip = "127.0.0.1"
	ResetLogin(ip, true)
	t.Cleanup(func() { ResetLogin(ip, true) })
	var hits atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("WWW-Authenticate", `Basic realm="camera"`)
		w.WriteHeader(401)
	}))
	defer h.Close()
	d := Device{IP: ip, BaseURL: h.URL}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := Fetch(ctx, d, Credentials{User: "known", Password: "once"}, "GET", "/x", "", nil, 1000)
			if e == nil {
				t.Error("accepted")
			}
		}()
	}
	wg.Wait()
	if hits.Load() != 2 || !Blocked(ip) || ResetLogin(ip, false) == nil || Blocked("192.0.2.2") {
		t.Fatal(hits.Load(), LockedHosts())
	}
	for _, s := range []string{"<retryLoginTime>1</retryLoginTime>", "<x>ter:NotAuthorized</x>", "Account Locked", `{"status":"Locked"}`} {
		if !LoginRejected(403, []byte(s)) {
			t.Fatal(s)
		}
	}
}
func TestAnonymousTimeAndObservedCollision(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get("Authorization") != "" || authPayload(b) {
			t.Fatal("clock probe carried credentials")
		}
		fmt.Fprint(w, "<UTCDateTime><Date><Year>2020</Year><Month>1</Month><Day>5</Day></Date><Time><Hour>10</Hour><Minute>0</Minute><Second>0</Second></Time></UTCDateTime>")
	}))
	defer h.Close()
	r := CheckLogin(context.Background(), Device{IP: "127.0.0.1", BaseURL: h.URL}, []string{"00:11:22:33:44:55 Vendor", "00-11-22-33-44-55", "02:11:22:33:44:55"})
	if !r.ClockWarning || r.ClockSeconds == nil || len(r.MACs) != 2 {
		t.Fatal(r)
	}
	a, e := AuxiliaryPlan("192.168.1.64", "255.255.255.0", []string{"192.168.4.9/24"}, true)
	if e != nil || !a.NeedsAlias || !a.Inactive || !a.RemoveAfter {
		t.Fatal(a, e)
	}
}
func TestMedia2OptionsBeforeWrite(t *testing.T) {
	var sets, options atomic.Int32
	var h *httptest.Server
	h = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s := string(b)
		op, body := "", ""
		switch {
		case strings.Contains(s, "<GetServices "):
			op = "GetServices"
			body = "<Service><Namespace>" + media2NS + "</Namespace><XAddr>" + h.URL + "/media2</XAddr></Service>"
		case strings.Contains(s, "<GetVideoEncoderConfigurations "):
			op = "GetVideoEncoderConfigurations"
			body = `<Configurations token="enc" GovLength="25" Profile="Main"><Name>Front</Name><Encoding>H264</Encoding><Resolution><Width>640</Width><Height>480</Height></Resolution><RateControl><FrameRateLimit>25</FrameRateLimit><BitrateLimit>1024</BitrateLimit></RateControl><Quality>5</Quality></Configurations>`
		case strings.Contains(s, "<GetVideoEncoderConfigurationOptions "):
			op = "GetVideoEncoderConfigurationOptions"
			options.Add(1)
			body = `<Options GovLengthRange="1 120" FrameRatesSupported="15 25" ProfilesSupported="Main" ConstantBitRateSupported="true"><Encoding>H265</Encoding><ResolutionsAvailable><Width>1920</Width><Height>1080</Height></ResolutionsAvailable><BitrateRange><Min>100</Min><Max>8192</Max></BitrateRange></Options>`
		case strings.Contains(s, "<SetVideoEncoderConfiguration "):
			op = "SetVideoEncoderConfiguration"
			sets.Add(1)
			if options.Load() == 0 || !strings.Contains(s, "1920") || !strings.Contains(s, "Front") || !strings.Contains(s, "H265") {
				t.Error("missing option validation or lost settings")
			}
		default:
			t.Errorf("unknown operation")
			return
		}
		fmt.Fprintf(w, "<%sResponse>%s</%sResponse>", op, body, op)
	}))
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	d := Device{IP: "127.0.0.1", BaseURL: h.URL}
	v := EncoderSettings{"H.265", 1920, 1080, 30, 25, 2048, "CBR"}
	if e := setEncoder(ctx, d, Credentials{}, v); e == nil || sets.Load() != 0 {
		t.Fatal(e)
	}
	v.FPS = 25
	if e := setEncoder(ctx, d, Credentials{}, v); e != nil || sets.Load() != 1 {
		t.Fatal(e)
	}
}

func TestLastAttemptHeaderStopsBeforeCredentials(t *testing.T) {
	const ip = "127.0.0.1"
	ResetLogin(ip, true)
	t.Cleanup(func() { ResetLogin(ip, true) })
	var hit atomic.Int32
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit.Add(1)
		if r.Header.Get("Authorization") != "" {
			t.Error("spent final attempt")
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="cam"`)
		w.Header().Set("X-Remaining-Login-Attempts", "1")
		w.WriteHeader(401)
	}))
	defer h.Close()
	_, e := Fetch(context.Background(), Device{IP: ip, BaseURL: h.URL}, Credentials{User: "known", Password: "known"}, "GET", "/", "", nil, 2048)
	if e == nil || hit.Load() != 1 || !Blocked(ip) {
		t.Fatal(e, hit.Load())
	}
}
