// SPDX-License-Identifier: GPL-3.0-only
package watchdiag

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"netpulse.mobile/internal/nvrmetrics"
)

var ErrSampleDenied = errors.New("录像机拒绝 RTSP 鉴权，已跳过后续通道")

type SampleFunc func(context.Context, Device, string, string, string, int) (float64, float64, error)

func StreamURL(d Device, channel string) (string, error) {
	n, err := strconv.Atoi(channel)
	if err != nil || n < 1 || n > 2048 || !PrivateIP(d.IP) {
		return "", errors.New("录像机地址或通道编号无效")
	}
	root := "rtsp://" + net.JoinHostPort(d.IP, "554")
	switch cameraVendor(d.Vendor) {
	case "hikvision":
		return fmt.Sprintf("%s/Streaming/Channels/%d01", root, n), nil
	case "dahua":
		return fmt.Sprintf("%s/cam/realmonitor?channel=%d&subtype=0", root, n), nil
	default:
		return "", errors.New("请选择海康或大华录像机")
	}
}

func samplingPlan(row Recorder, channel string) []string {
	if row.Error != "" {
		return nil
	}
	if channel != "" && channel != "first8" {
		if slices.Contains(row.OnlineChannels, channel) || slices.ContainsFunc(row.Streams.Streams, func(s nvrmetrics.Stream) bool { return s.ID == channel }) {
			return []string{channel}
		}
		return nil
	}
	known := row.OnlineChannels
	if channel == "first8" {
		if len(known) == 0 {
			for _, stream := range row.Streams.Streams {
				if stream.ID != "" {
					known = append(known, stream.ID)
				}
			}
		}
		return known[:min(8, len(known))]
	}
	if len(known) > 16 || row.Online > 16 {
		return nil
	}
	var ids []string
	for _, id := range known {
		i := slices.IndexFunc(row.Streams.Streams, func(s nvrmetrics.Stream) bool { return s.ID == id })
		if i < 0 || ((row.Streams.Streams[i].LiveKbps <= 0 || row.Streams.Streams[i].FPS <= 0) && row.Streams.Streams[i].SampleKbps <= 0) {
			ids = append(ids, id)
		}
	}
	return ids
}

func collectSamples(ctx context.Context, row *Recorder, device selectedRecorder, channel string, sample SampleFunc) {
	if sample == nil {
		return
	}
	plan := samplingPlan(*row, channel)
	if len(plan) == 0 {
		return
	}
	row.Streams.Streams = slices.Clone(row.Streams.Streams)
	for _, id := range plan {
		if ctx.Err() != nil {
			row.SampleNotice = "RTSP 取样到达本轮时间上限，可手动继续。"
			return
		}
		phase, cancel := context.WithTimeout(ctx, 6*time.Second)
		kbps, fps, err := sample(phase, device.device, id, device.user, device.password, 2)
		cancel()
		if errors.Is(err, ErrSampleDenied) {
			row.SampleNotice = ErrSampleDenied.Error()
			return
		}
		if err != nil || kbps <= 0 {
			row.SampleNotice = "部分通道未取得 RTSP 样本，保留设备上报数据。"
			continue
		}
		at := slices.IndexFunc(row.Streams.Streams, func(s nvrmetrics.Stream) bool { return s.ID == id })
		if at < 0 {
			row.Streams.Streams = append(row.Streams.Streams, nvrmetrics.Stream{ID: id})
			at = len(row.Streams.Streams) - 1
		}
		row.Streams.Streams[at].SampleKbps = kbps
		row.Streams.Streams[at].SampleFPS = fps
	}
}

func automaticSamples(ctx context.Context, rows []Recorder, devices []selectedRecorder, sample SampleFunc) {
	phase, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	queue := make(chan int, len(rows))
	for i := range rows {
		queue <- i
	}
	close(queue)
	var wg sync.WaitGroup
	for range min(2, len(rows)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range queue {
				collectSamples(phase, &rows[i], devices[i], "", sample)
			}
		}()
	}
	wg.Wait()
}
