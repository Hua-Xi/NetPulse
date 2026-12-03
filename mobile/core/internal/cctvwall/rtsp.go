package cctvwall

import (
	"bytes"
	"context"
	"errors"
	"github.com/bluenviron/gortsplib/v4"
	"github.com/bluenviron/gortsplib/v4/pkg/base"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/gortsplib/v4/pkg/liberrors"
	"github.com/pion/rtp"
	"image/jpeg"
	"net"
	"net/url"
	"netpulse.mobile/internal/cctv"
	"netpulse.mobile/internal/cctvguard"
	"time"
)

var errFormat = errors.New("摄像头没有可用的浏览器视频轨道")
var errDenied = errors.New("设备拒绝凭据，已暂停请求，请先核对账号和密码")

func jpegPacket(data []byte) (packet, error) {
	cfg, e := jpeg.DecodeConfig(bytes.NewReader(data))
	if e != nil || len(data) > 8<<20 || cfg.Width > 8192 || cfg.Height > 8192 {
		return packet{}, errFormat
	}
	return packet{mode: "MJPEG", codec: "JPEG", w: cfg.Width, h: cfg.Height, data: data, key: true}, nil
}

func pull(ctx context.Context, d cctv.Device, raw string, allowH264 bool, send func(packet)) (problem error) {
	u, e := base.ParseURL(raw)
	if e != nil {
		return errFormat
	}
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		port = "554"
	}
	target := net.JoinHostPort(host, port)
	release, e := cctvguard.Acquire(ctx, host)
	if e != nil {
		return e
	}
	defer func() {
		if release != nil {
			release()
		}
		var status liberrors.ErrClientBadStatusCode
		if errors.As(problem, &status) && (status.Code == 401 || status.Code == 403 || status.Code == 423) {
			cctvguard.Trip(host)
			problem = errDenied
		}
	}()
	if d.User != "" {
		u.User = url.UserPassword(d.User, d.Password)
	}
	tcp := gortsplib.TransportTCP
	c := gortsplib.Client{Transport: &tcp, ReadTimeout: 6 * time.Second, WriteTimeout: 3 * time.Second,
		DialContext: func(dc context.Context, network, address string) (net.Conn, error) {
			if address != target {
				return nil, errors.New("拒绝跨设备跳转")
			}
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(dc, network, address)
		}, OnDecodeError: func(error) {}, OnPacketLost: func(error) {}}
	if e = c.Start(u.Scheme, u.Host); e != nil {
		return e
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, c.Close)
	defer stop()
	desc, _, e := c.Describe(u)
	if e != nil {
		return e
	}
	var h *format.H264
	var j *format.MJPEG
	hm, jm := desc.FindFormat(&h), desc.FindFormat(&j)
	frameErr := make(chan error, 1)
	produced := make(chan struct{}, 1)
	emit := func(p packet) {
		send(p)
		select {
		case produced <- struct{}{}:
		default:
		}
	}
	if hm != nil && allowH264 {
		dec, err := h.CreateDecoder()
		if err != nil {
			return err
		}
		if _, e = c.Setup(desc.BaseURL, hm, 0, 0); e != nil {
			return e
		}
		var m mux
		m.sps, m.pps = h.SafeParams()
		c.OnPacketRTP(hm, h, func(pkt *rtp.Packet) {
			au, err := dec.Decode(pkt)
			if err != nil {
				return
			}
			pts, ok := c.PacketPTS2(hm, pkt)
			if !ok {
				return
			}
			if err = m.push(au, pts, emit); err != nil {
				select {
				case frameErr <- err:
				default:
				}
			}
		})
	} else if jm != nil {
		dec, err := j.CreateDecoder()
		if err != nil {
			return err
		}
		if _, e = c.Setup(desc.BaseURL, jm, 0, 0); e != nil {
			return e
		}
		c.OnPacketRTP(jm, j, func(pkt *rtp.Packet) {
			b, err := dec.Decode(pkt)
			if err == nil {
				p, err := jpegPacket(b)
				if err == nil {
					emit(p)
				}
			}
		})
	} else {
		return errFormat
	}
	if _, e = c.Play(nil); e != nil {
		return e
	}
	release()
	release = nil
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	deadline := time.NewTimer(8 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-produced:
			if !deadline.Stop() {
				select {
				case <-deadline.C:
				default:
				}
			}
			deadline.Reset(8 * time.Second)
		case <-deadline.C:
			return errors.New("摄像头未返回可播放的视频帧")
		case err := <-frameErr:
			return err
		case err := <-done:
			return err
		}
	}
}
