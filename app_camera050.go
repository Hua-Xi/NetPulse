package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/cctvwall"
	"netpulse/internal/remote"
)

func (a *App) PreviewCameraBatch(devices []cctvprov.Device, c cctvprov.Change, login cameradesk.Login) (cameradesk.Preview, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-preview")
	if err != nil {
		return cameradesk.Preview{}, err
	}
	defer end()
	selected := make([]cctvprov.Device, len(devices))
	for i, device := range devices {
		selected[i] = a.cameraDevice(device)
	}
	return a.cameraDesk.Prepare(ctx, a.store, selected, c, login)
}
func (a *App) ApplyCameraBatch(ticket string, login cameradesk.Login) ([]cctvprov.Result, error) {
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-config")
	if err != nil {
		return nil, err
	}
	defer end()
	return a.cameraDesk.Apply(ctx, a.store, ticket, login)
}

type CameraFrame struct {
	IP       string `json:"ip"`
	Name     string `json:"name"`
	JPEG     string `json:"jpeg"`
	Captured string `json:"captured"`
	Message  string `json:"message"`
}

func (a *App) SaveCameraRecoveryQR(encoded string) (string, error) {
	return a.SaveCameraRecoveryPNG(encoded, "unspecified")
}

func (a *App) CameraSnapshots(devices []cctvprov.Device, login cameradesk.Login) ([]CameraFrame, error) {
	if len(devices) == 0 || len(devices) > 16 {
		return nil, errors.New("每页可以抓取 1–16 路画面")
	}
	return a.cameraFrames(devices, login, "camera-snapshots")
}

func (a *App) CameraExportFrames(devices []cctvprov.Device, login cameradesk.Login) ([]CameraFrame, error) {
	return a.cameraFrames(devices, login, "camera-export")
}
func (a *App) cameraFrames(devices []cctvprov.Device, login cameradesk.Login, key string) ([]CameraFrame, error) {
	if len(devices) < 1 || len(devices) > 16 {
		return nil, errors.New("一次可以读取 1–16 路画面")
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, key)
	if err != nil {
		return nil, err
	}
	defer end()
	ips := make([]string, len(devices))
	for i, dev := range devices {
		ips[i] = dev.IP
	}
	off, _ := a.CameraOffSubnet(ips)
	offSubnet := make(map[string]bool, len(off))
	for _, ip := range off {
		offSubnet[ip] = true
	}
	jobs := make(chan int, len(devices))
	frames := make([]CameraFrame, len(devices))
	for i := range devices {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	for n := 0; n < min(len(devices), 4); n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				dev := a.cameraDevice(devices[i])
				frame := CameraFrame{IP: dev.IP, Name: dev.Name}
				timeout, cancel := context.WithTimeout(ctx, 8*time.Second)
				cred, e := cameradesk.Credentials(timeout, a.store, dev, login)
				if e == nil {
					var jpeg []byte
					jpeg, e = cctvwall.Snapshot(timeout, dev, cred)
					if e == nil {
						jpeg, e = wallThumbnail(jpeg)
					}
					if e == nil {
						if key == "camera-snapshots" {
							a.phone.mu.Lock()
							if dev.IP == a.phone.target {
								a.phone.frame = remote.Frame{JPEG: jpeg, At: time.Now()}
							}
							a.phone.mu.Unlock()
						}
						frame.JPEG = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)
					}
				}
				cancel()
				if e != nil {
					frame.Message = e.Error()
					if offSubnet[dev.IP] {
						frame.Message = "目标不在本机直连网段 · " + frame.Message
					}
				}
				frame.Captured = time.Now().Format("2006-01-02 15:04:05")
				frames[i] = frame
			}
		}()
	}
	wg.Wait()
	return frames, ctx.Err()
}

func (a *App) OpenCameraStream(id string, dev cctvprov.Device, login cameradesk.Login, main bool) (string, error) {
	b, err := hex.DecodeString(id)
	if err != nil || len(b) != 16 {
		return "", errors.New("无效的看图会话")
	}
	ctx, end, err := a.fieldJobs.begin(a.ctx, "camera-stream-"+id, dev.IP)
	if err != nil {
		return "", err
	}
	select {
	case a.streamSlots <- struct{}{}:
	case <-ctx.Done():
		end()
		return "", ctx.Err()
	case <-time.After(3 * time.Second):
		end()
		return "", errors.New("已有 16 路画面在播放")
	}
	release := func() { <-a.streamSlots; end() }
	cred, err := cameradesk.Credentials(ctx, a.store, a.cameraDevice(dev), login)
	if err != nil {
		release()
		return "", err
	}
	stream, err := cctvwall.Open(ctx, dev, cred, main)
	if err != nil {
		release()
		return "", err
	}
	go func() {
		defer release()
		select {
		case <-ctx.Done():
		case <-stream.Done():
		}
		stream.Close()
	}()
	return stream.URL, nil
}

func (a *App) CameraReceipts() ([]cameradesk.Receipt, error) {
	return cameradesk.Receipts(a.ctx, a.store)
}
