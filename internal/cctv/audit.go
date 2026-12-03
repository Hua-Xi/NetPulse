// Package cctv samples explicitly selected RTSP streams without storing media.
package cctv

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"netpulse/data"
	"netpulse/internal/cameradesk"
	"netpulse/internal/cctvprov"
	"netpulse/internal/storage"
	"netpulse/internal/vault"
	"strings"
	"sync"
)

type Rule struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Action string `json:"action"`
}

func Rules() []Rule {
	var r []Rule
	if e := json.Unmarshal(data.CCTV, &r); e != nil {
		panic(e)
	}
	return r
}

type Request struct {
	CameraMACs map[string]string `json:"-"`
	Targets    []string          `json:"targets"`
	Seconds    int               `json:"seconds"`
	Transport  string            `json:"transport"`
	User       string            `json:"user"`
	Password   string            `json:"password"`
	Remember   bool              `json:"remember"`
}
type Result struct {
	Endpoint      string  `json:"endpoint"`
	Transport     string  `json:"transport"`
	Tracks        []Track `json:"tracks"`
	Metrics       Metrics `json:"metrics"`
	Issue         string  `json:"issue"`
	Tips          []Rule  `json:"tips"`
	authenticated bool
}

func match(r Result) []Rule {
	m := r.Metrics
	loss := m.Missing > 0
	jitter := m.Jitter > 30
	auth := strings.Contains(r.Issue, "401") || strings.Contains(r.Issue, "403") || strings.Contains(r.Issue, "防锁号")
	signals := map[string]bool{
		"h265": len(r.Tracks) > 0 && r.Tracks[0].Codec == "H265", "gop": m.KeyInterval != nil && *m.KeyInterval > 2000, "loss": loss, "jitter": jitter, "flood": loss && jitter, "uplink": loss || m.Mbps >= 75, "mtu": loss && r.Transport == "UDP", "poe": strings.Contains(r.Issue, "中断"), "clock": auth, "auth": auth, "route": strings.Contains(r.Issue, "连接失败"), "nat": r.Transport == "UDP" && m.Packets == 0, "substream": m.Packets > 0 && m.FPS < 12, "track": strings.Contains(r.Issue, "SDP") || strings.Contains(r.Issue, "404")}
	var out []Rule
	for _, v := range Rules() {
		if signals[v.ID] {
			out = append(out, v)
		}
	}
	return out
}
func one(ctx context.Context, db *storage.Store, raw string, cfg Request) (r Result) {
	defer func() { r.Tips = match(r) }()
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || len(raw) > 2048 || u.Scheme != "rtsp" || u.Hostname() == "" || u.Fragment != "" || strings.ContainsAny(raw, "\r\n\x00 ") {
		r.Issue = "请输入完整的 RTSP 视频地址"
		return
	}
	cred := credentials{cfg.User, cfg.Password}
	if u.User != nil {
		cred.User = u.User.Username()
		cred.Password, _ = u.User.Password()
		u.User = nil
	}
	if strings.ContainsAny(cred.User+cred.Password, "\r\n\x00") {
		r.Issue = "账号或密码格式无效"
		return
	}
	r.Endpoint = "rtsp://" + u.Host
	sum := sha256.Sum256([]byte(u.String()))
	slot := vault.Slot{Namespace: "cctv", Name: hex.EncodeToString(sum[:])}
	if db != nil && cred.User == "" {
		dev := cctvprov.Device{IP: u.Hostname(), MAC: cfg.CameraMACs[u.Hostname()]}
		if _, endpointErr := dev.Endpoint(); endpointErr == nil {
			managed, lookupErr := cameradesk.Credentials(ctx, db, dev, cameradesk.Login{})
			if lookupErr == nil {
				cred = credentials{managed.User, managed.Password}
			} else if !errors.Is(lookupErr, cameradesk.ErrCredentialsMissing) {
				r.Issue = "当前用户无法读取摄像头凭据"
				return
			}
		}
	}
	if db != nil && cred.User == "" {
		b, e := slot.Get(ctx, db)
		defer clear(b)
		if e != nil || len(b) > 0 && json.Unmarshal(b, &cred) != nil {
			r.Issue = "当前用户无法读取摄像头凭据"
			return
		}
	}
	if cctvprov.Blocked(u.Hostname()) {
		r.Issue = "登录已暂停，请先核对账号、时钟和设备身份"
		return
	}
	if e = sample(ctx, u, cred, cfg.Seconds, cfg.Transport, &r); e != nil {
		r.Issue = e.Error()
		return
	}
	if db != nil && cfg.Remember && r.authenticated {
		b, _ := json.Marshal(cred)
		defer clear(b)
		if e = slot.Put(ctx, db, b); e != nil {
			r.Issue = "已完成采样，摄像头凭据保存失败"
		}
	}
	return
}
func Audit(ctx context.Context, db *storage.Store, cfg Request) ([]Result, error) {
	if cfg.Seconds == 0 {
		cfg.Seconds = 3
	}
	if cfg.Transport == "" {
		cfg.Transport = "auto"
	}
	if cfg.Seconds < 1 || cfg.Seconds > 10 || len(cfg.Targets) < 1 || len(cfg.Targets) > 16 || len(cfg.User)+len(cfg.Password) > 2048 || (cfg.Transport != "auto" && cfg.Transport != "tcp" && cfg.Transport != "udp") {
		return nil, errors.New("请输入 1–16 路摄像头、1–10 秒和有效传输方式")
	}
	out := make([]Result, len(cfg.Targets))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < min(3, len(out)); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := range jobs {
				if ctx.Err() != nil {
					return
				}
				out[n] = one(ctx, db, cfg.Targets[n], cfg)
			}
		}()
	}
loop:
	for n := range out {
		select {
		case jobs <- n:
		case <-ctx.Done():
			break loop
		}
	}
	close(jobs)
	wg.Wait()
	return out, ctx.Err()
}
