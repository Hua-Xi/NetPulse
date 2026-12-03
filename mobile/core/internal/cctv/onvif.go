package cctv

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1" // ONVIF UsernameToken PasswordDigest.
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	devNS     = "http://www.onvif.org/ver10/device/wsdl"
	mediaNS   = "http://www.onvif.org/ver10/media/wsdl"
	ptzNS     = "http://www.onvif.org/ver20/ptz/wsdl"
	imagingNS = "http://www.onvif.org/ver20/imaging/wsdl"
)

func escape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
func (c *camera) soap(ctx context.Context, path, ns, op, body string) ([]byte, error) {
	security := ""
	if c.User != "" {
		nonce := make([]byte, 16)
		if _, e := rand.Read(nonce); e != nil {
			return nil, e
		}
		created := time.Now().UTC().Format(time.RFC3339Nano)
		digest := sha1.Sum(append(nonce, []byte(created+c.Password)...))
		const wss = "http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-"
		security = fmt.Sprintf(`<s:Header><wsse:Security xmlns:wsse="%swssecurity-secext-1.0.xsd" xmlns:wsu="%swssecurity-utility-1.0.xsd"><wsse:UsernameToken><wsse:Username>%s</wsse:Username><wsse:Password Type="%susername-token-profile-1.0#PasswordDigest">%s</wsse:Password><wsse:Nonce EncodingType="%ssoap-message-security-1.0#Base64Binary">%s</wsse:Nonce><wsu:Created>%s</wsu:Created></wsse:UsernameToken></wsse:Security></s:Header>`, wss, wss, escape(c.User), wss, base64.StdEncoding.EncodeToString(digest[:]), wss, base64.StdEncoding.EncodeToString(nonce), created)
	}
	data := fmt.Sprintf(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope" xmlns:m="%s" xmlns:tt="http://www.onvif.org/ver10/schema">%s<s:Body><m:%s>%s</m:%s></s:Body></s:Envelope>`, ns, security, op, body, op)
	b, e := c.request(ctx, "POST", path, `application/soap+xml; charset=utf-8; action="`+ns+"/"+op+`"`, []byte(data), 2<<20)
	if e != nil {
		return nil, e
	}
	dec := xml.NewDecoder(bytes.NewReader(b))
	found := false
	for {
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("设备返回无效 SOAP 数据")
		}
		if s, ok := t.(xml.StartElement); ok {
			if s.Name.Local == "Fault" {
				return nil, errors.New("设备不支持该 ONVIF 操作或参数")
			}
			if s.Name.Local == op+"Response" {
				found = true
			}
		}
	}
	if !found {
		return nil, errors.New("设备缺少 ONVIF 响应")
	}
	return b, nil
}

type profile struct {
	Token  string `xml:"token,attr"`
	Name   string `xml:"Name"`
	Source struct {
		Token       string `xml:"token,attr"`
		SourceToken string `xml:"SourceToken"`
	} `xml:"VideoSourceConfiguration"`
}
type onvifInfo struct {
	Media, PTZ, Imaging string
	Profiles            []profile
	AllProfiles         []profile
}

func (c *camera) services(ctx context.Context) (onvifInfo, error) {
	var d onvifInfo
	b, e := c.soap(ctx, "/onvif/device_service", devNS, "GetCapabilities", "<m:Category>All</m:Category>")
	if e != nil {
		return d, e
	}
	var caps struct {
		Body struct {
			R struct {
				C struct {
					Media, PTZ, Imaging struct {
						Addr string `xml:"XAddr"`
					}
				} `xml:"Capabilities"`
			} `xml:"GetCapabilitiesResponse"`
		} `xml:"Body"`
	}
	if e = xml.Unmarshal(b, &caps); e != nil {
		return d, e
	}
	d.Media, d.PTZ, d.Imaging = caps.Body.R.C.Media.Addr, caps.Body.R.C.PTZ.Addr, caps.Body.R.C.Imaging.Addr
	if d.Media == "" {
		return d, errors.New("设备未提供 ONVIF Media 服务")
	}
	b, e = c.soap(ctx, d.Media, mediaNS, "GetProfiles", "")
	if e != nil {
		return d, e
	}
	var p struct {
		Body struct {
			R struct {
				Profiles []profile `xml:"Profiles"`
			} `xml:"GetProfilesResponse"`
		} `xml:"Body"`
	}
	if e = xml.Unmarshal(b, &p); e != nil {
		return d, e
	}
	// Profiles may include substreams for the same physical input. Index unique sources.
	d.AllProfiles = p.Body.R.Profiles
	seen := map[string]bool{}
	for _, v := range p.Body.R.Profiles {
		if v.Token == "" {
			continue
		}
		key := v.Source.SourceToken
		if key == "" {
			key = v.Token
		}
		if !seen[key] {
			d.Profiles = append(d.Profiles, v)
			seen[key] = true
		}
	}
	if c.Channel > len(d.Profiles) {
		return d, errors.New("未找到该通道的 ONVIF 配置")
	}
	return d, nil
}
func (c *camera) snapshot(ctx context.Context) ([]byte, error) {
	var path string
	switch c.Vendor {
	case "hikvision":
		path = fmt.Sprintf("/ISAPI/Streaming/channels/%d/picture", c.Channel*100+1)
	case "dahua":
		path = "/cgi-bin/snapshot.cgi?channel=" + strconv.Itoa(c.Channel)
	default:
		d, e := c.services(ctx)
		if e != nil {
			return nil, e
		}
		b, e := c.soap(ctx, d.Media, mediaNS, "GetSnapshotUri", "<m:ProfileToken>"+escape(d.Profiles[c.Channel-1].Token)+"</m:ProfileToken>")
		if e != nil {
			return nil, e
		}
		var s struct {
			URI string `xml:"Body>GetSnapshotUriResponse>MediaUri>Uri"`
		}
		if e = xml.Unmarshal(b, &s); e != nil {
			return nil, e
		}
		if s.URI == "" {
			return nil, errors.New("设备没有返回抓图地址")
		}
		path = s.URI
	}
	return c.request(ctx, "GET", path, "", nil, 5<<20)
}
func (c *camera) lens(ctx context.Context, action string) error {
	if action == "flip" && c.Vendor != "onvif" {
		return c.flipVendor(ctx)
	}
	if action != "zoomIn" && action != "zoomOut" && action != "focus" && action != "flip" {
		return errors.New("未知镜头操作")
	}
	d, e := c.services(ctx)
	if e != nil {
		return e
	}
	p := d.Profiles[c.Channel-1]
	token := escape(p.Token)
	switch action {
	case "zoomIn", "zoomOut":
		if d.PTZ == "" {
			return errors.New("设备未提供 PTZ 服务")
		}
		x := "0.1"
		if action == "zoomOut" {
			x = "-0.1"
		}
		_, e = c.soap(ctx, d.PTZ, ptzNS, "RelativeMove", "<m:ProfileToken>"+token+"</m:ProfileToken><m:Translation><tt:Zoom x=\""+x+"\"/></m:Translation>")
	case "focus":
		if d.Imaging == "" || p.Source.SourceToken == "" {
			return errors.New("设备未提供成像服务")
		}
		_, e = c.soap(ctx, d.Imaging, imagingNS, "SetImagingSettings", "<m:VideoSourceToken>"+escape(p.Source.SourceToken)+"</m:VideoSourceToken><m:ImagingSettings><tt:Focus><tt:AutoFocusMode>AUTO</tt:AutoFocusMode></tt:Focus></m:ImagingSettings>")
	case "flip":
		return c.rotateONVIF(ctx, d.Media, p.Source.Token)
	}
	return e
}
func (c *camera) flipVendor(ctx context.Context) error {
	if c.Vendor == "dahua" {
		prefix := fmt.Sprintf("VideoInOptions[%d].", c.Channel-1)
		m, e := c.dahuaConfig(ctx, "VideoInOptions")
		if e != nil {
			return e
		}
		// A 180 degree rotation reverses both axes.
		f, ok := m[prefix+"Flip"]
		mi, ok2 := m[prefix+"Mirror"]
		if !ok || !ok2 || (f != "true" && f != "false") || (mi != "true" && mi != "false") {
			return errors.New("设备未提供翻转与镜像选项")
		}
		return c.setDahua(ctx, url.Values{prefix + "Flip": {strconv.FormatBool(f != "true")}, prefix + "Mirror": {strconv.FormatBool(mi != "true")}})
	}
	path := fmt.Sprintf("/ISAPI/Image/channels/%d/imageFlip", c.Channel)
	b, e := c.request(ctx, "GET", path, "", nil, 1<<20)
	if e != nil {
		return e
	}
	mode, _, _, e := xmlValue(b, "ImageFlip", "imageFlipStyle")
	if e != nil {
		return e
	}
	next := map[string]string{"OFF": "CENTER", "CENTER": "OFF", "LEFTRIGHT": "UPDOWN", "UPDOWN": "LEFTRIGHT"}[strings.ToUpper(mode)]
	if next == "" {
		return errors.New("设备未提供 180 度翻转模式")
	}
	return c.setXML(ctx, path, b, "ImageFlip", "imageFlipStyle", next)
}
