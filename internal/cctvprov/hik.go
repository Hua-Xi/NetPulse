package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

type replacement struct {
	value string
	found bool
}

// Patch individual text nodes without re-encoding vendor extensions or namespace prefixes.
func hikPatch(data []byte, edits map[string]*replacement) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var stack []string
	var out bytes.Buffer
	var prev int64
	for {
		start := dec.InputOffset()
		t, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, errors.New("设备 XML 没读完整")
		}
		switch v := t.(type) {
		case xml.StartElement:
			stack = append(stack, strings.ToLower(v.Name.Local))
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) < 2 {
				continue
			}
			edit := edits[strings.Join(stack[len(stack)-2:], "/")]
			if edit == nil {
				continue
			}
			out.Write(data[prev:start])
			out.WriteString(esc(edit.value))
			prev = dec.InputOffset()
			edit.found = true
		}
	}
	out.Write(data[prev:])
	return out.Bytes(), nil
}
func hikOverlay(ctx context.Context, d Device, cr Credentials, c Change) error {
	const channel = "/ISAPI/System/Video/inputs/channels/1"
	get := func(path string) ([]byte, error) { return Fetch(ctx, d, cr, "GET", path, "", nil, 1<<20) }
	put := func(path string, data []byte) error {
		out, e := Fetch(ctx, d, cr, "PUT", path, "application/xml", data, 65536)
		if e != nil {
			return e
		}
		if first(out, "statusCode", "") != "1" {
			return errors.New("海康设备未确认通道或叠字设置")
		}
		receipt(ctx, "overlay", nil)
		return nil
	}
	b, e := get(channel + "/overlays")
	if e != nil {
		return e
	}
	name := &replacement{value: c.Name}
	enabled := &replacement{value: "true"}
	clock := &replacement{}
	edits := map[string]*replacement{}
	if c.Name != "" {
		edits["channelnameoverlay/name"] = name
		edits["channelnameoverlay/enabled"] = enabled
	}
	if c.TimeOSD != nil {
		clock.value = strconv.FormatBool(*c.TimeOSD)
		edits["datetimeoverlay/enabled"] = clock
	}
	updated, e := hikPatch(b, edits)
	if e != nil {
		return e
	}
	if c.TimeOSD != nil && !clock.found {
		return errors.New("该机型未提供时间水印开关")
	}
	// On common IPC firmware the displayed channel name lives in VideoInputChannel.
	if c.Name != "" && !name.found {
		b, e := get(channel)
		if e != nil {
			return e
		}
		channelData, e := hikPatch(b, map[string]*replacement{"videoinputchannel/name": name})
		if e != nil {
			return e
		}
		if !name.found {
			return errors.New("该机型未提供通道名称字段")
		}
		if e = put(channel, channelData); e != nil {
			return e
		}
	}
	return put(channel+"/overlays", updated)
}
