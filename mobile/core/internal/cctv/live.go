package cctv

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"image/jpeg"
	"net"
	"net/url"
	"strings"
)

func (d Device) ValidateLive() error { _, e := d.open(false); return e }

func (d Device) LiveURI(ctx context.Context, main bool) (string, error) {
	c, e := d.open(false)
	if e != nil {
		return "", e
	}
	stream := 2
	if main {
		stream = 1
	}
	addr := "rtsp://" + net.JoinHostPort(c.origin.Hostname(), "554")
	switch c.Vendor {
	case "hikvision":
		return fmt.Sprintf("%s/Streaming/Channels/%d", addr, c.Channel*100+stream), nil
	case "dahua":
		return fmt.Sprintf("%s/cam/realmonitor?channel=%d&subtype=%d", addr, c.Channel, stream-1), nil
	}
	release, e := c.enter(ctx)
	if e != nil {
		return "", e
	}
	defer release()
	i, e := c.services(ctx)
	if e != nil {
		return "", e
	}
	p := i.Profiles[c.Channel-1]
	if !main && p.Source.SourceToken != "" {
		for _, other := range i.AllProfiles {
			if other.Token != "" && other.Token != p.Token && other.Source.SourceToken == p.Source.SourceToken {
				p = other
				break
			}
		}
	}
	data, e := c.soap(ctx, i.Media, mediaNS, "GetStreamUri", "<m:StreamSetup><tt:Stream>RTP-Unicast</tt:Stream><tt:Transport><tt:Protocol>RTSP</tt:Protocol></tt:Transport></m:StreamSetup><m:ProfileToken>"+escape(p.Token)+"</m:ProfileToken>")
	if e != nil {
		return "", e
	}
	var reply struct {
		URI string `xml:"Body>GetStreamUriResponse>MediaUri>Uri"`
	}
	if xml.Unmarshal(data, &reply) != nil {
		return "", errCameraResponse
	}
	u, e := url.Parse(reply.URI)
	if e != nil || u.Scheme != "rtsp" || u.Hostname() != c.origin.Hostname() || u.Fragment != "" {
		return "", errors.New("摄像头返回了其他地址或无效 RTSP 地址")
	}
	u.User = nil
	for k := range u.Query() {
		if strings.Contains(strings.ToLower(k), "pass") || strings.Contains(strings.ToLower(k), "token") || strings.EqualFold(k, "auth") {
			return "", errors.New("设备返回了含凭据的 RTSP 地址")
		}
	}
	return u.String(), nil
}

func (d Device) LiveSnapshot(ctx context.Context, main bool) ([]byte, error) {
	c, e := d.open(false)
	if e != nil {
		return nil, e
	}
	release, e := c.enter(ctx)
	if e != nil {
		return nil, e
	}
	defer release()
	var b []byte
	if c.Vendor == "hikvision" && !main {
		b, e = c.request(ctx, "GET", fmt.Sprintf("/ISAPI/Streaming/channels/%d/picture", c.Channel*100+2), "", nil, 5<<20)
		if e != nil && !strings.Contains(e.Error(), "404") {
			return nil, e
		}
	}
	if len(b) == 0 {
		b, e = c.snapshot(ctx)
	}
	if e != nil {
		return nil, e
	}
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(b))
	if e != nil || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 32<<20 {
		return nil, errors.New("设备未返回有效 JPEG 抓图")
	}
	return b, nil
}
