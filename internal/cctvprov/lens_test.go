package cctvprov

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFourLensControlsUseAdvertisedCapabilities(t *testing.T) {
	var h *httptest.Server
	h = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		s := string(b)
		op, body := "", ""
		switch {
		case strings.Contains(s, "<GetCapabilities "):
			op = "GetCapabilities"
			body = "<Media><XAddr>" + h.URL + "/media</XAddr></Media>"
		case strings.Contains(s, "<GetProfiles "):
			op = "GetProfiles"
			body = `<Profiles token="pr"><VideoSourceConfiguration token="vc"><SourceToken>vs</SourceToken></VideoSourceConfiguration><PTZConfiguration token="ptz"/></Profiles>`
		case strings.Contains(s, "<GetServices "):
			op = "GetServices"
			for _, k := range []string{"ptz", "imaging"} {
				body += "<Service><Namespace>http://www.onvif.org/ver20/" + k + "/wsdl</Namespace><XAddr>" + h.URL + "/" + k + "</XAddr></Service>"
			}
		case strings.Contains(s, "<GetConfigurationOptions "):
			op = "GetConfigurationOptions"
			body = "<RelativeZoomTranslationSpace><URI>space</URI><XRange><Min>-1</Min><Max>1</Max></XRange></RelativeZoomTranslationSpace>"
		case strings.Contains(s, "<RelativeMove "):
			op = "RelativeMove"
			if !strings.Contains(s, "tt:Zoom") || strings.Contains(s, "PanTilt") {
				t.Error("unexpected movement")
			}
		case strings.Contains(s, "<GetOptions "):
			op = "GetOptions"
			body = "<Options><Focus><AutoFocusModes>AUTO</AutoFocusModes></Focus></Options>"
		case strings.Contains(s, "<SetImagingSettings "):
			op = "SetImagingSettings"
			if !strings.Contains(s, ">AUTO<") {
				t.Error("missing autofocus")
			}
		case strings.Contains(s, "<GetVideoSourceConfigurationOptions "):
			op = "GetVideoSourceConfigurationOptions"
			body = "<Rotate><Mode>ON</Mode><DegreeList><Items>180</Items></DegreeList></Rotate>"
		case strings.Contains(s, "<GetVideoSourceConfiguration "):
			op = "GetVideoSourceConfiguration"
			body = `<Configuration token="vc"><SourceToken>vs</SourceToken><Bounds width="1920"/></Configuration>`
		case strings.Contains(s, "<SetVideoSourceConfiguration "):
			op = "SetVideoSourceConfiguration"
			if !strings.Contains(s, ">180<") || !strings.Contains(s, "1920") {
				t.Error("lost rotation or settings")
			}
		default:
			t.Error("unexpected operation")
			w.WriteHeader(500)
			return
		}
		fmt.Fprintf(w, "<%sResponse>%s</%sResponse>", op, body, op)
	}))
	defer h.Close()
	for _, a := range []string{"zoomIn", "zoomOut", "focus", "flip"} {
		if e := Lens(context.Background(), Device{IP: "127.0.0.1", BaseURL: h.URL}, Credentials{}, a); e != nil {
			t.Fatal(a, e)
		}
	}
}
