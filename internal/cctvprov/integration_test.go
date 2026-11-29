package cctvprov

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/projectio"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectBundleOmitsCameraSecrets(t *testing.T) {
	ctx := context.Background()
	db, e := storage.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	p, e := db.Project(ctx, "default")
	if e != nil {
		t.Fatal(e)
	}
	const secret = "camera-password-for-transfer-test"
	s := vault.Slot{Namespace: "cctv", Name: "camera-login-test"}
	if e := s.Put(ctx, db, []byte(`{"User":"tech","Password":"`+secret+`"}`)); e != nil {
		t.Fatal(e)
	}
	if e := db.LogInspection(ctx, "camera-batch", "127.0.0.1", "设备已接收变更"); e != nil {
		t.Fatal(e)
	}
	b, e := projectio.Export(ctx, db, p)
	if e != nil || bytes.Contains(b, []byte(secret)) || bytes.Contains(b, []byte("camera-login-test")) {
		t.Fatal("camera credential in project bundle", e)
	}
}
func TestPasswordAndNetworkReceipts(t *testing.T) {
	for _, ok := range []bool{false, true} {
		t.Run(fmt.Sprint(ok), func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				a := r.Header.Get("Content-Type")
				op := a[strings.LastIndex(a, "/")+1:]
				op = strings.TrimSuffix(op, "\"")
				out := ""
				raw, _ := io.ReadAll(r.Body)
				b := string(raw)
				switch op {
				case "GetUsers":
					out = "<User><Username>tech</Username><UserLevel>Operator</UserLevel></User>"
				case "SetUser":
					if !strings.Contains(b, "<tt:UserLevel>Operator</tt:UserLevel>") {
						t.Error("privilege changed")
					}
				case "GetSystemDateAndTime":
					out = "<DateTimeType>Manual</DateTimeType><DaylightSavings>false</DaylightSavings><TimeZone><TZ>CST-8</TZ></TimeZone>"
				case "SetSystemDateAndTime":
					if !strings.Contains(b, "<tt:TZ>CST-8</tt:TZ>") || !strings.Contains(b, "<DateTimeType>NTP</DateTimeType>") {
						t.Error("time settings not preserved")
					}
				case "GetHostname":
					out = "<HostnameInformation><Name>old-name</Name></HostnameInformation>"
				case "SetNetworkInterfaces":
					if !ok {
						http.Error(w, "failure-with-sensitive-detail", 403)
						return
					}
					out = "<RebootNeeded>true</RebootNeeded>"
				}
				fmt.Fprintf(w, "<%sResponse>%s</%sResponse>", op, out, op)
			}))
			defer s.Close()
			p, e := Preview([]Device{{IP: "127.0.0.1", BaseURL: s.URL, Interface: "eth0"}}, Change{Hostname: "east-door", RotatePassword: true, StartIP: "192.168.4.100", Mask: "255.255.255.0", NTP: "192.168.4.1"}, nil)
			if e != nil {
				t.Fatal(e)
			}
			v, e := Apply(context.Background(), p, func(Device) (Credentials, error) { return Credentials{"tech", "old-password", "new-password"}, nil }, func(Result) error { return nil })
			if e != nil || len(v) != 1 || v[0].OK != ok || v[0].RebootNeeded != ok || !v[0].PasswordChanged || len(v[0].Applied) < 4 || strings.Contains(v[0].Message, "sensitive") {
				t.Fatal(v, e)
			}
		})
	}
}
