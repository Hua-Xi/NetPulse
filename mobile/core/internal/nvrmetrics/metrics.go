// SPDX-License-Identifier: GPL-3.0-only
package nvrmetrics

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"net/netip"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Stream struct {
	FullRate   bool    `json:"fullRate,omitempty"`
	SampleKbps float64 `json:"sampleKbps,omitempty"`
	SampleFPS  float64 `json:"sampleFPS,omitempty"`
	ID         string  `json:"id"`
	IP         string  `json:"ip,omitempty"`
	Codec      string  `json:"codec,omitempty"`
	Width      int     `json:"width,omitempty"`
	Height     int     `json:"height,omitempty"`
	FPS        float64 `json:"fps,omitempty"`
	ConfigKbps float64 `json:"configKbps,omitempty"`
	LiveKbps   float64 `json:"liveKbps,omitempty"`
}

type Summary struct {
	Depth       *Depth   `json:"depth,omitempty"`
	Streams     []Stream `json:"streams"`
	High        []Stream `json:"high"`
	LiveMbps    float64  `json:"liveMbps"`
	ConfigMbps  float64  `json:"configMbps"`
	LiveCount   int      `json:"liveCount"`
	ConfigCount int      `json:"configCount"`
	SavingsMbps float64  `json:"savingsMbps"`
}

func (s Stream) rate() float64 {
	if s.LiveKbps > 0 {
		return s.LiveKbps
	}
	return s.ConfigKbps
}

func summarize(rows map[string]Stream) Summary {
	r := Summary{Streams: []Stream{}, High: []Stream{}}
	for _, row := range rows {
		r.Streams = append(r.Streams, row)
		if row.LiveKbps > 0 {
			r.LiveCount++
			r.LiveMbps += row.LiveKbps / 1000
		}
		if row.ConfigKbps > 0 {
			r.ConfigCount++
			r.ConfigMbps += row.ConfigKbps / 1000
		}
		rate := row.rate()
		if row.Codec == "H.264" || rate > 4000 {
			r.High = append(r.High, row)
			r.SavingsMbps += math.Max(0, rate-4000) / 1000
		}
	}
	sort.Slice(r.Streams, func(i, j int) bool {
		a, _ := strconv.Atoi(r.Streams[i].ID)
		b, _ := strconv.Atoi(r.Streams[j].ID)
		return a < b
	})
	sort.Slice(r.High, func(i, j int) bool {
		if a, b := r.High[i].rate(), r.High[j].rate(); a != b {
			return a > b
		}
		return r.High[i].ID < r.High[j].ID
	})
	return r
}

func validID(raw string) string {
	i, e := strconv.Atoi(raw)
	if e != nil || i < 1 || i > 2048 {
		return ""
	}
	return strconv.Itoa(i)
}

func num(raw string) float64 {
	n, e := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if e != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 1e7 {
		return 0
	}
	return n
}

func cleanIP(raw string) string {
	ip, e := netip.ParseAddr(strings.TrimSpace(raw))
	if e == nil && ip.Is4() && (ip.IsPrivate() || ip.IsLinkLocalUnicast()) {
		return ip.String()
	}
	return ""
}

func field(row *Stream, k, v string) {
	v = strings.Trim(strings.TrimSpace(v), "\"")
	switch strings.ToLower(k) {
	case "ipaddress", "deviceaddress", "address", "ip":
		if ip := cleanIP(v); ip != "" {
			row.IP = ip
		}
	case "videocodectype", "compression", "videocodec":
		codec := strings.NewReplacer(".", "", "-", "", "_", "", " ", "").Replace(strings.ToLower(v))
		switch codec {
		case "h264", "avc":
			row.Codec = "H.264"
		case "h265", "hevc":
			row.Codec = "H.265"
		case "smart265", "h265+", "h265plus":
			row.Codec = "Smart265"
		}
	case "h265plusenabled", "smartcodecenable", "smartcodec":
		if v == "true" && row.Codec == "H.265" {
			row.Codec = "Smart265"
		}
	case "videoresolutionwidth", "width":
		row.Width = int(num(v))
	case "videoresolutionheight", "height":
		row.Height = int(num(v))
	case "maxframerate", "videoframerate":
		fps, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(fps) || math.IsInf(fps, 0) || fps < 0 || fps > 100000 {
			break
		}
		row.FullRate = fps == 0
		if fps > 120 {
			fps /= 100
		}
		row.FPS = fps
	case "fps", "framerate":
		row.FPS = num(v)
	case "vbruppercap", "constantbitrate", "bitrate", "maxbitrate", "bitrateupperlimit":
		row.ConfigKbps = math.Max(row.ConfigKbps, num(v))
	case "realtimebitrate", "currentbitrate", "currentkbps", "videobitrate":
		row.LiveKbps = num(v)
	}
}

func hik(rows map[string]Stream, data []byte) error {
	d := xml.NewDecoder(bytes.NewReader(data))
	for {
		t, e := d.Token()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return errors.New("通道配置 XML 不完整")
		}
		start, ok := t.(xml.StartElement)
		if !ok {
			continue
		}
		kind := start.Name.Local
		if kind != "InputProxyChannel" && kind != "InputProxyChannelStatus" && kind != "StreamingChannel" {
			continue
		}
		var v struct {
			ID       string `xml:"id"`
			Source   string `xml:"sourceInputPortDescriptor>ipAddress"`
			StreamIP string `xml:"ipAddress"`
			Current  string `xml:"currentBitRate"`
			Video    struct {
				Input    string `xml:"videoInputChannelID"`
				Codec    string `xml:"videoCodecType"`
				Smart    string `xml:"SmartCodec>enabled"`
				Width    string `xml:"videoResolutionWidth"`
				Height   string `xml:"videoResolutionHeight"`
				FPS      string `xml:"maxFrameRate"`
				AltFPS   string `xml:"videoFrameRate"`
				Cap      string `xml:"vbrUpperCap"`
				Constant string `xml:"constantBitRate"`
				Live     string `xml:"currentBitRate"`
			} `xml:"Video"`
		}
		if e = d.DecodeElement(&v, &start); e != nil {
			return e
		}
		if kind == "StreamingChannel" {
			id, e := strconv.Atoi(v.ID)
			if e != nil || id < 101 || id%100 != 1 {
				continue
			}
			v.ID = strconv.Itoa(id / 100)
			if v.Video.Input != "" && v.Video.Input != "0" {
				v.ID = v.Video.Input
			}
		}
		id := validID(v.ID)
		if id == "" {
			continue
		}
		r := rows[id]
		r.ID = id
		if v.Video.FPS == "" {
			v.Video.FPS = v.Video.AltFPS
		}
		for _, pair := range [][2]string{
			{"ipAddress", v.Source}, {"ipAddress", v.StreamIP}, {"videoCodecType", v.Video.Codec}, {"smartCodec", v.Video.Smart},
			{"width", v.Video.Width}, {"height", v.Video.Height}, {"maxFrameRate", v.Video.FPS},
			{"vbrUpperCap", v.Video.Cap}, {"constantBitRate", v.Video.Constant}, {"currentBitRate", v.Video.Live}, {"currentBitRate", v.Current},
		} {
			if pair[1] != "" {
				field(&r, pair[0], pair[1])
			}
		}
		rows[id] = r
	}
}

var dahuaPath = regexp.MustCompile(`^(?:table\.)?(Encode|RemoteDevice|EncodeInfo|ChannelVideoInfo)\[(\d{1,4})\]\.(?:(?:MainFormat\[0\]|MainStream)\.)?(?:Video\.)?(\w+)$`)

func dahua(rows map[string]Stream, data []byte) {
	for _, line := range strings.Split(string(data), "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		m := dahuaPath.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		i, _ := strconv.Atoi(m[2])
		id := validID(strconv.Itoa(i + 1))
		if id == "" {
			continue
		}
		r := rows[id]
		r.ID = id
		field(&r, m[3], v)
		rows[id] = r
	}
}

// Inspect uses only fixed read endpoints, never connects to IPs listed by devices,
// and stops advancing the request sequence on an authentication rejection.
func Inspect(ctx context.Context, vendor string, get func(context.Context, string) ([]byte, error), authFailed func(error) bool, channelData []byte) (Summary, []string, error) {
	var paths []string
	rows := map[string]Stream{}
	switch vendor {
	case "hikvision":
		_ = hik(rows, channelData)
		paths = []string{"/ISAPI/ContentMgmt/InputProxy/channels", "/ISAPI/Streaming/channels"}
	case "dahua":
		paths = []string{"/cgi-bin/configManager.cgi?action=getConfig&name=RemoteDevice", "/cgi-bin/configManager.cgi?action=getConfig&name=Encode"}
	default:
		return Summary{}, nil, nil
	}
	var notes []string
	for _, path := range paths {
		if ctx.Err() != nil {
			return summarize(rows), notes, ctx.Err()
		}
		payload, err := get(ctx, path)
		if err != nil && authFailed(err) {
			return summarize(rows), notes, err
		}
		if err == nil {
			if vendor == "hikvision" {
				err = hik(rows, payload)
			} else {
				dahua(rows, payload)
			}
		}
		if err != nil {
			notes = append(notes, fmt.Sprintf("部分通道参数未上报（%d 项）", len(notes)+1))
		}
	}
	summary := summarize(rows)
	depth, err := inspectDepth(ctx, vendor, get, authFailed)
	summary.Depth = &depth
	return summary, notes, err
}
