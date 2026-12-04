// SPDX-License-Identifier: GPL-3.0-only
package nvrmetrics

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestHikStreamsAndUnknown(t *testing.T) {
	source := `<InputProxyChannelList><InputProxyChannel><id>1</id><sourceInputPortDescriptor><ipAddress>10.0.1.8</ipAddress></sourceInputPortDescriptor></InputProxyChannel><InputProxyChannel><id>2</id></InputProxyChannel></InputProxyChannelList>`
	streams := `<StreamingChannelList><StreamingChannel><id>101</id><Video><videoCodecType>H.264</videoCodecType><videoResolutionWidth>3840</videoResolutionWidth><videoResolutionHeight>2160</videoResolutionHeight><maxFrameRate>2500</maxFrameRate><vbrUpperCap>8000</vbrUpperCap><currentBitRate>6200</currentBitRate></Video></StreamingChannel><StreamingChannel><id>102</id><Video><vbrUpperCap>9000</vbrUpperCap></Video></StreamingChannel></StreamingChannelList>`
	out, _, err := Inspect(context.Background(), "hikvision", func(_ context.Context, path string) ([]byte, error) {
		if strings.Contains(path, "InputProxy") {
			return []byte(source), nil
		}
		return []byte(streams), nil
	}, func(error) bool { return false }, nil)
	if err != nil || len(out.Streams) != 2 || out.Streams[0].IP != "10.0.1.8" || out.Streams[0].FPS != 25 || out.Streams[0].Width != 3840 || out.LiveMbps != 6.2 || out.ConfigMbps != 8 || len(out.High) != 1 || out.LiveCount != 1 || out.ConfigCount != 1 || out.Streams[1].Codec != "" {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestDahuaReadStopsOnDenied(t *testing.T) {
	denial := errors.New("403")
	count := 0
	_, _, err := Inspect(context.Background(), "dahua", func(context.Context, string) ([]byte, error) { count++; return nil, denial }, func(err error) bool { return errors.Is(err, denial) }, nil)
	if !errors.Is(err, denial) || count != 1 {
		t.Fatalf("鉴权拒绝后不得继续发请求：%d %v", count, err)
	}
}

func TestHikFullFrameRateAndAlternateTag(t *testing.T) {
	rows := map[string]Stream{}
	err := hik(rows, []byte(`<StreamingChannelList>
<StreamingChannel><id>101</id><Video><maxFrameRate>0</maxFrameRate></Video></StreamingChannel>
<StreamingChannel><id>201</id><Video><videoFrameRate>2500</videoFrameRate></Video></StreamingChannel>
<StreamingChannel><id>301</id><Video><maxFrameRate>unknown</maxFrameRate></Video></StreamingChannel>
</StreamingChannelList>`))
	if err != nil || !rows["1"].FullRate || rows["1"].FPS != 0 || rows["2"].FPS != 25 || rows["3"].FullRate {
		t.Fatalf("%+v %v", rows, err)
	}
}
