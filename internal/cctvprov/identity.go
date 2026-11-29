package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"strings"
)

func setScopeName(ctx context.Context, d Device, cr Credentials, name string) error {
	b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, "GetScopes", "")
	if e != nil {
		return e
	}
	const prefix = "onvif://www.onvif.org/name/"
	var buf strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(b))
	for {
		t, e := dec.Token()
		if e != nil {
			break
		}
		s, ok := t.(xml.StartElement)
		if !ok || s.Name.Local != "Scopes" {
			continue
		}
		var scope struct{ ScopeDef, ScopeItem string }
		if e := dec.DecodeElement(&scope, &s); e != nil {
			return errors.New("设备的名称信息读不全")
		}
		if !strings.EqualFold(scope.ScopeDef, "Configurable") {
			continue
		}
		if !strings.HasPrefix(scope.ScopeItem, prefix) {
			buf.WriteString("<Scopes>" + esc(scope.ScopeItem) + "</Scopes>")
		}
	}
	buf.WriteString("<Scopes>" + esc(prefix+url.PathEscape(name)) + "</Scopes>")
	_, e = soap(ctx, d, cr, "/onvif/device_service", devNS, "SetScopes", buf.String())
	return e
}
func ntpMode(ctx context.Context, d Device, cr Credentials) error {
	b, e := soap(ctx, d, cr, "/onvif/device_service", devNS, "GetSystemDateAndTime", "")
	if e != nil {
		return e
	}
	if strings.EqualFold(first(b, "DateTimeType", ""), "NTP") {
		return nil
	}
	day := first(b, "DaylightSavings", "")
	if day != "true" && day != "false" && day != "1" && day != "0" {
		return errors.New("未读到设备夏令时设置，已保留原校时模式")
	}
	body := "<DateTimeType>NTP</DateTimeType><DaylightSavings>" + day + "</DaylightSavings>"
	if tz := first(b, "TZ", ""); tz != "" {
		body += "<TimeZone><tt:TZ>" + esc(tz) + "</tt:TZ></TimeZone>"
	}
	_, e = soap(ctx, d, cr, "/onvif/device_service", devNS, "SetSystemDateAndTime", body)
	return e
}
