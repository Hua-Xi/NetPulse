package nvr

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"netpulse/internal/cctvprov"
	"strings"
	"sync/atomic"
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
				case "/ISAPI/Streaming/channels":
					w.Write([]byte(`<StreamingChannelList><StreamingChannel><id>101</id><Video><videoCodecType>H.264</videoCodecType><vbrUpperCap>6000</vbrUpperCap></Video></StreamingChannel></StreamingChannelList>`))
				case "/ISAPI/ContentMgmt/InputProxy/channels":
					w.Write([]byte(`<InputProxyChannelList><InputProxyChannel><id>1</id><sourceInputPortDescriptor><ipAddress>10.0.5.6</ipAddress></sourceInputPortDescriptor></InputProxyChannel></InputProxyChannelList>`))
				case "/cgi-bin/configManager.cgi":
					w.Write([]byte("table.Encode[0].MainFormat[0].Video.BitRate=6000\ntable.Encode[0].MainFormat[0].Video.Compression=H.264"))
				case "/cgi-bin/storageDevice.cgi":
					w.Write([]byte("list[0].Detail[0].IsError=false\nlist[0].Detail[0].TotalBytes=1073741824\nlist[0].TotalBytes=1073741824"))
				case "/ISAPI/System/Network/EHome", "/ISAPI/System/Network/ISUP", "/ISAPI/System/Network/GB28181Service", "/ISAPI/System/Network/EZVIZ", "/ISAPI/ContentMgmt/record/tracks", "/ISAPI/System/time", "/cgi-bin/global.cgi":
					w.WriteHeader(http.StatusNotFound)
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
			if r.StreamSummary.ConfigMbps != 6 || len(r.StreamSummary.High) != 1 {
				t.Fatal(r.StreamSummary)
			}
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), cr.Password) || strings.Contains(string(b), cr.User) {
				t.Fatal("report leaked credentials")
			}
		})
	}
}

func TestNVRRejectsOnlyOneCredentialAttempt(t *testing.T) {
	cctvprov.ResetLogin("127.0.0.1", true)
	defer cctvprov.ResetLogin("127.0.0.1", true)
	for _, status := range []int{401, 403} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			cctvprov.ResetLogin("127.0.0.1", true)
			var attempts, requests atomic.Int32
			h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if _, _, ok := r.BasicAuth(); ok {
					attempts.Add(1)
					w.WriteHeader(status)
					return
				}
				w.Header().Set("WWW-Authenticate", `Basic realm="read-only"`)
				w.WriteHeader(http.StatusUnauthorized)
			}))
			defer h.Close()
			_, err := Read(context.Background(), cctvprov.Device{IP: "127.0.0.1", Vendor: "hikvision", BaseURL: h.URL}, cctvprov.Credentials{User: "site", Password: "wrong"})
			if err == nil || attempts.Load() != 1 || requests.Load() != 2 {
				t.Fatalf("%v credentials=%d requests=%d", err, attempts.Load(), requests.Load())
			}
		})
	}
}
