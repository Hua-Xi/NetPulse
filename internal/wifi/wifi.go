// Package wifi reads local WLAN observations. Signal-based load is an estimate, not airtime.
package wifi

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

type AP struct {
	SSID      string `json:"ssid"`
	BSSID     string `json:"bssid"`
	Band      string `json:"band"`
	Interface string `json:"interface"`
	Channel   int    `json:"channel"`
	RSSI      int    `json:"rssi"`
	Quality   int    `json:"quality"`
}
type Channel struct {
	Band    string `json:"band"`
	Channel int    `json:"channel"`
	Count   int    `json:"count"`
	Load    int    `json:"load"`
}
type Report struct {
	TimedOut       bool      `json:"timedOut,omitempty"`
	APs            []AP      `json:"aps"`
	Channels       []Channel `json:"channels"`
	Recommended24  int       `json:"recommended24"`
	Recommended5   int       `json:"recommended5"`
	LocationDenied bool      `json:"locationDenied"`
	Note           string    `json:"note"`
}
type Connection struct {
	SSID           string `json:"ssid"`
	BSSID          string `json:"bssid"`
	Interface      string `json:"interface"`
	Connected      bool   `json:"connected"`
	Quality        int    `json:"quality"`
	LocationDenied bool   `json:"locationDenied"`
	Note           string `json:"note"`
}
type RoamEvent struct {
	At            string `json:"at"`
	Kind          string `json:"kind"`
	SSID          string `json:"ssid"`
	BSSID         string `json:"bssid"`
	PreviousBSSID string `json:"previousBSSID"`
	Quality       int    `json:"quality"`
	Note          string `json:"note"`
}

const scanTimeout = 8 * time.Second
const wifiTimeoutNote = "读取附近 Wi-Fi 超时。请检查无线网卡是否启用，以及「Windows 设置 → 隐私和安全性 → 位置」中的定位与桌面应用权限。"

var scanLock sync.Mutex

func Scan(parent context.Context) (Report, error) {
	ctx, cancel := context.WithTimeout(parent, scanTimeout)
	defer cancel()
	return waitForScan(ctx, &scanLock, scanNative)
}

// Native WLAN calls may wait on an unresponsive driver. Keep at most one such call in flight.
func waitForScan(ctx context.Context, lock *sync.Mutex, read func(context.Context) (Report, error)) (Report, error) {
	if !lock.TryLock() {
		return Report{Note: "上一次无线驱动读取尚未结束。请稍后重试，或在 Windows 设置中关闭再开启 Wi-Fi。"}, nil
	}
	type response struct {
		report Report
		err    error
	}
	done := make(chan response, 1)
	go func() {
		r, err := read(ctx)
		lock.Unlock()
		done <- response{r, err}
	}()
	select {
	case result := <-done:
		if errors.Is(result.err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Report{TimedOut: true, Note: wifiTimeoutNote}, nil
		}
		return result.report, result.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return Report{TimedOut: true, Note: wifiTimeoutNote}, nil
		}
		return Report{}, errors.New("已停止 Wi-Fi 扫描")
	}
}

const locationNote = "Windows 拒绝读取 Wi-Fi 位置数据。请在「设置 → 隐私和安全性 → 位置」开启定位服务和「允许桌面应用访问你的位置」，然后重试。"

func frequency(khz uint32) (string, int) {
	mhz := int(khz / 1000)
	switch {
	case mhz == 2484:
		return "2.4GHz", 14
	case mhz >= 2412 && mhz <= 2472 && (mhz-2407)%5 == 0:
		return "2.4GHz", (mhz - 2407) / 5
	case mhz >= 5005 && mhz <= 5895 && (mhz-5000)%5 == 0:
		return "5GHz", (mhz - 5000) / 5
	case mhz == 5935:
		return "6GHz", 2
	case mhz >= 5955 && mhz <= 7115 && (mhz-5950)%5 == 0:
		return "6GHz", (mhz - 5950) / 5
	default:
		return "未知", 0
	}
}
func summarize(r *Report) {
	sort.SliceStable(r.APs, func(i, j int) bool { return r.APs[i].RSSI > r.APs[j].RSSI })
	// Use the strongest sighting per BSSID even when two local adapters saw it.
	type key struct {
		mac, band string
		channel   int
	}
	seen := map[key]bool{}
	aps := []AP{}
	five := map[int]bool{36: true, 40: true, 44: true, 48: true, 149: true, 153: true, 157: true, 161: true, 165: true}
	for channel := 52; channel <= 64; channel += 4 {
		five[channel] = true
	}
	for channel := 100; channel <= 144; channel += 4 {
		five[channel] = true
	}
	for _, a := range r.APs {
		k := key{a.BSSID, a.Band, a.Channel}
		if !seen[k] {
			aps = append(aps, a)
			seen[k] = true
		}
		if a.Band == "5GHz" {
			five[a.Channel] = true
		}
	}
	ch5 := []int{}
	for ch := range five {
		ch5 = append(ch5, ch)
	}
	sort.Ints(ch5)
	for _, band := range []string{"2.4GHz", "5GHz"} {
		channels := ch5
		if band == "2.4GHz" {
			channels = []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13}
		}
		best, bestLoad, has := 0, 0, false
		for _, c := range channels {
			item := Channel{Band: band, Channel: c}
			for _, a := range aps {
				if a.Band != band {
					continue
				}
				has = true
				d := a.Channel - c
				if d < 0 {
					d = -d
				}
				if d == 0 {
					item.Count++
				}
				strength := max(1, min(100, a.Quality))
				if band == "2.4GHz" && d < 5 {
					item.Load += (strength*(5-d) + 4) / 5
				} else if band == "5GHz" && d == 0 {
					item.Load += strength
				}
			}
			r.Channels = append(r.Channels, item)
			if band == "2.4GHz" && c != 1 && c != 6 && c != 11 {
				continue
			}
			// At equal observed load, prefer a non-DFS channel.
			preferNonDFS := band == "5GHz" && best >= 52 && best <= 144 && (c < 52 || c > 144)
			if best == 0 || item.Load < bestLoad || item.Load == bestLoad && preferNonDFS {
				best, bestLoad = c, item.Load
			}
		}
		if has && !r.LocationDenied {
			if band == "2.4GHz" {
				r.Recommended24 = best
			} else {
				r.Recommended5 = best
			}
		}
	}
}
func transition(prev *Connection, c Connection, at time.Time) (out []RoamEvent) {
	add := func(k, n string) {
		e := RoamEvent{At: at.Format(time.RFC3339Nano), Kind: k, SSID: c.SSID, BSSID: c.BSSID, Quality: c.Quality, Note: n}
		if prev != nil {
			e.PreviousBSSID = prev.BSSID
		}
		out = append(out, e)
	}
	switch {
	case !c.Connected:
		if prev == nil || prev.Connected {
			add("disconnect", "当前未连接 Wi-Fi")
		}
	case prev == nil || !prev.Connected:
		add("connect", "已连接 Wi-Fi")
	case prev.Interface != c.Interface || prev.SSID != c.SSID:
		add("connect", "无线网卡或网络已切换")
	case prev.BSSID != c.BSSID:
		add("roam", "已漫游到另一个 AP")
	}
	if c.Connected && (prev == nil && c.Quality < 50 || prev != nil && (prev.Quality >= 50 && c.Quality < 50 || prev.Quality-c.Quality >= 15)) {
		add("drop", "无线信号跌落")
	}
	return
}
func Track(ctx context.Context, interval time.Duration, emit func(RoamEvent)) error {
	return track(ctx, interval, emit, Current)
}
func track(ctx context.Context, interval time.Duration, emit func(RoamEvent), sample func(context.Context) (Connection, error)) error {
	if interval < time.Second || interval > time.Minute || emit == nil {
		return errors.New("漫游采样间隔请选择 1–60 秒")
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	var prev *Connection
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		c, err := sample(ctx)
		if err != nil {
			return err
		}
		if c.LocationDenied {
			return errors.New(c.Note)
		}
		for _, e := range transition(prev, c, time.Now()) {
			emit(e)
		}
		prev = &c
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}
