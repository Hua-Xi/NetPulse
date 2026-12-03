package cctv

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
	"time"
)

// Serve the camera's native JPEG stream while keeping credentials on its selected origin.
func (d Device) LiveMJPEG(ctx context.Context, main bool, send func([]byte) error) error {
	c, e := d.open(false)
	if e != nil {
		return e
	}
	stream := 2
	if main {
		stream = 1
	}
	u := *c.origin
	switch c.Vendor {
	case "hikvision":
		u.Path = fmt.Sprintf("/ISAPI/Streaming/channels/%d/httppreview", c.Channel*100+stream)
	case "dahua":
		u.Path = "/cgi-bin/mjpg/video.cgi"
		u.RawQuery = fmt.Sprintf("channel=%d&subtype=%d", c.Channel, stream-1)
	default:
		return errors.New("此设备未提供已知 HTTP MJPEG 入口")
	}
	release, e := c.enter(ctx)
	if e != nil {
		return e
	}
	defer func() {
		if release != nil {
			release()
		}
	}()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	watchdog := time.AfterFunc(4*time.Second, cancel)
	defer watchdog.Stop()
	req, e := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if e != nil {
		return e
	}
	client := *httpClient
	client.Timeout = 0
	res, e := client.Do(req)
	if e != nil {
		return errCameraConnection
	}
	if res.StatusCode == 401 && d.User != "" {
		var challenge string
		for _, v := range res.Header.Values("WWW-Authenticate") {
			if challenge == "" || strings.HasPrefix(strings.ToLower(v), "digest ") {
				challenge = v
			}
		}
		res.Body.Close()
		if e = auth(challenge, req, d.User, d.Password); e != nil {
			return e
		}
		res, e = client.Do(req)
		if e != nil {
			return errCameraConnection
		}
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 423 {
		return c.reject()
	}
	if res.StatusCode != 200 {
		return httpFailure(res.StatusCode)
	}
	typ, params, e := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if e != nil || typ != "multipart/x-mixed-replace" || params["boundary"] == "" {
		return errUnsupported
	}
	release()
	release = nil
	reader := multipart.NewReader(res.Body, params["boundary"])
	for {
		part, e := reader.NextPart()
		if e != nil {
			return e
		}
		b, e := io.ReadAll(io.LimitReader(part, 5<<20+1))
		if e != nil || len(b) > 5<<20 {
			return errCameraResponse
		}
		if e = send(b); e != nil {
			return e
		}
		watchdog.Reset(5 * time.Second)
	}
}
