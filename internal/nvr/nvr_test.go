package nvr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/cctvprov"
	"strings"
	"testing"
)

func TestLocalRecorders(t *testing.T) {
	for _, v := range []string{"hikvision", "dahua"} {
		t.Run(v, func(t *testing.T) {
			cr := cctvprov.Credentials{User: "installer", Password: "secret-never-export"}
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if _, p, ok := r.BasicAuth(); !ok || p != cr.Password {
					w.Header().Set("WWW-Authenticate", `Basic realm="nvr"`)
					w.WriteHeader(401)
					return
				}
				switch r.URL.Path {
				case "/ISAPI/ContentMgmt/InputProxy/channels/status":
					w.Write([]byte("<list><InputProxyChannelStatus><id>1</id><online>false</online><chanDetectResult>passwordError</chanDetectResult><password>" + cr.Password + "</password></InputProxyChannelStatus></list>"))
				case "/ISAPI/ContentMgmt/Storage/hdd":
					w.Write([]byte("<list><hdd><id>1</id><status>ok</status><capacity>1024</capacity><recordDays>14</recordDays></hdd></list>"))
				case "/cgi-bin/api/LogicDeviceManager/getCameraState":
					w.Write([]byte(`{"states":[{"channel":0,"connectionState":"Unconnected","errorMessage":"UserOrPwdNotValid","password":"secret-never-export"}]}`))
				case "/cgi-bin/storageDevice.cgi":
					w.Write([]byte("list[0].Detail[0].IsError=false\nlist[0].Detail[0].TotalBytes=1073741824\nlist[0].TotalBytes=1073741824"))
				default:
					t.Error(r.URL)
					w.WriteHeader(404)
				}
			}))
			defer h.Close()
			r, e := Read(context.Background(), cctvprov.Device{IP: "127.0.0.1", BaseURL: h.URL, Vendor: v}, cr)
			if e != nil || len(r.Channels) != 1 || len(r.Disks) != 1 || r.Channels[0].Reason != "通道密码错误" || r.Disks[0].CapacityMB == nil || *r.Disks[0].CapacityMB != 1024 {
				t.Fatal(r, e)
			}
			if v == "dahua" && r.Disks[0].CoverageDays != nil {
				t.Fatal("guessed retention")
			}
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), cr.Password) || strings.Contains(string(b), cr.User) {
				t.Fatal("report leaked credentials")
			}
		})
	}
}
