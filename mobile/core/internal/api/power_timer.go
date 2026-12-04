package api

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"netpulse.mobile/internal/networkinput"
	"strconv"
	"strings"
	"syscall"
	"time"

	"netpulse.mobile/internal/cctvrtsp"
	"netpulse.mobile/internal/discovery"
	"netpulse.mobile/internal/network"
	"netpulse.mobile/internal/site"
)

type powerQuery struct {
	Receipt, IP, MAC, Serial string
	User, Password, Path     string
	Port                     int
}
type powerReading struct {
	AtMS      int64  `json:"atMs,omitempty"`
	State     string `json:"state"`
	Detail    string `json:"detail"`
	Responded bool   `json:"responded,omitempty"`
}

func (s *Server) powerScope(q powerQuery) (*surveyRead, error) {
	_, generation := s.store.CaptureIdentity()
	s.surveys.mu.Lock()
	read := s.surveys.current
	s.surveys.mu.Unlock()
	if read == nil || q.Receipt == "" || q.Receipt != read.receipt || read.scope.generation != generation {
		return nil, errors.New("扫描记录或现场已变化，请重新选择设备")
	}
	links := s.net.Links()
	link, err := surveyLink(links, read.scope.mode, read.link.Name, read.link.IP)
	if err != nil || surveyNetworkKey(links, link) != read.scope.network || link.NetworkID != read.link.NetworkID || link.Index != read.link.Index || link.Prefix != read.link.Prefix || link.Gateway != read.link.Gateway {
		return nil, errors.New("计时使用的网卡已变化，请重新扫描")
	}
	for _, other := range links.Interfaces {
		if other.Name != link.Name && other.IP == link.IP {
			return nil, errors.New("多块网卡共用本机地址，请核对计时网卡")
		}
	}
	return read, nil
}

func verifiedPowerDevice(ids []observedID, q powerQuery) bool {
	mac := site.UnicastMAC(q.MAC)
	if q.MAC != "" && mac == "" {
		return false
	}
	count, match := 0, false
	for _, id := range ids {
		if id.IP == q.IP {
			count++
			match = !id.Conflict && id.MAC == mac && id.Serial == q.Serial
		} else if mac != "" && mac == id.MAC || q.Serial != "" && q.Serial == id.Serial {
			return false
		}
	}
	return count == 1 && match
}

type portAnswer struct {
	atMS               int64
	port               int
	connected, refused bool
}

func managementRead(ctx context.Context, local, target netip.Addr, ports []int) powerReading {
	ctx, cancel := context.WithTimeout(ctx, 950*time.Millisecond)
	defer cancel()
	replies := make(chan portAnswer, len(ports))
	for _, port := range ports {
		go func(port int) {
			d := net.Dialer{LocalAddr: &net.TCPAddr{IP: local.AsSlice()}}
			c, err := d.DialContext(ctx, "tcp4", net.JoinHostPort(target.String(), strconv.Itoa(port)))
			if c != nil {
				c.Close()
			}
			replies <- portAnswer{time.Now().UnixMilli(), port, err == nil, errors.Is(err, syscall.ECONNREFUSED)}
		}(port)
	}
	result := powerReading{State: "waiting", Detail: "管理端口尚未连通"}
	for range ports {
		r := <-replies
		if r.connected {
			return powerReading{r.atMS, "ok", fmt.Sprintf("TCP/%d 握手成功", r.port), true}
		}
		if r.refused {
			if !result.Responded {
				result.AtMS = r.atMS
			}
			result.Responded = true
			result.Detail = "主机已应答，管理端口拒绝连接"
		}
	}
	return result
}

func discoverPowerDevice(ctx context.Context, local, target netip.Addr) powerReading {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	responses := make(chan string, 2)
	go func() {
		echo := network.SessionGatewayEcho(local.String(), target.String())
		if echo != nil {
			if _, e := echo(ctx); e == nil {
				responses <- "ICMP 应答"
				return
			}
		}
		responses <- ""
	}()
	go func() {
		if discovery.DirectedONVIF(ctx, local, target) {
			responses <- "定向 ONVIF 发现应答"
		} else {
			responses <- ""
		}
	}()
	for i := 0; i < 2; i++ {
		if reason := <-responses; reason != "" {
			return powerReading{time.Now().UnixMilli(), "ok", reason, true}
		}
	}
	return powerReading{State: "waiting", Detail: "等待设备应答"}
}

func (s *Server) powerRead(r *http.Request, stage string) (any, error) {
	var q powerQuery
	if e := parse(r, &q); e != nil {
		return nil, e
	}
	return s.readPowerStage(r.Context(), q, stage)
}
func (s *Server) readPowerStage(parent context.Context, q powerQuery, stage string) (powerReading, error) {
	read, e := s.powerScope(q)
	if e != nil {
		return powerReading{}, e
	}
	q.IP = networkinput.Normalize(q.IP)
	q.Serial = networkinput.Normalize(q.Serial)
	target, e := netip.ParseAddr(q.IP)
	local, le := netip.ParseAddr(read.link.IP)
	if e != nil || le != nil || !target.Is4() || !local.Is4() || target == local || !target.IsGlobalUnicast() && !target.IsLinkLocalUnicast() || target.IsLoopback() {
		return powerReading{}, errors.New("请选择现场设备的 IPv4 地址")
	}
	if !verifiedPowerDevice(read.identities, q) {
		return powerReading{State: "ambiguous", Detail: "设备身份有冲突，应答归属待核对"}, nil
	}
	for _, n := range network.ARPNeighbors() {
		if n.IP == q.IP && n.Interface == read.link.Name && q.MAC != "" && site.UnicastMAC(n.MAC) != site.UnicastMAC(q.MAC) {
			return powerReading{State: "ambiguous", Detail: "当前邻居 MAC 与所选设备不一致，应答归属待核对"}, nil
		}
	}
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if _, err := s.powerScope(q); err != nil {
					cancel()
					return
				}
			}
		}
	}()
	var reading powerReading
	switch stage {
	case "discovery":
		reading = discoverPowerDevice(ctx, local, target)
	case "management":
		reading = managementRead(ctx, local, target, []int{80, 443, 8000, 37777})
	case "media":
		if q.User == "" || q.Password == "" {
			return powerReading{State: "untested", Detail: "未测（未提供授权视频凭据）"}, nil
		}
		if q.Port < 1 || q.Port > 65535 || !strings.HasPrefix(q.Path, "/") || strings.HasPrefix(q.Path, "//") || strings.ContainsAny(q.Path, "\r\n#") {
			return powerReading{}, errors.New("请填写有效的 RTSP 端口与媒体路径")
		}
		raw := "rtsp://" + net.JoinHostPort(q.IP, strconv.Itoa(q.Port)) + q.Path
		u, err := url.Parse(raw)
		if err != nil || u.User != nil || u.Hostname() != q.IP {
			return powerReading{}, errors.New("RTSP 元数据无效")
		}
		var frameAt time.Time
		frameAt, err = cctvrtsp.FirstFrame(ctx, cctvrtsp.Request{URL: raw, Username: q.User, Password: q.Password, Seconds: 4}, local)
		switch {
		case err == nil:
			reading = powerReading{frameAt.UnixMilli(), "ok", "收到完整的视频 RTP 帧", true}
		case errors.Is(err, cctvrtsp.ErrNotReady), errors.Is(err, cctvrtsp.ErrNoFrame):
			reading = powerReading{State: "waiting", Detail: err.Error()}
		default:
			reading = powerReading{State: "failed", Detail: err.Error()}
		}
	default:
		return powerReading{}, errors.New("无效的计时阶段")
	}
	if _, err := s.powerScope(q); err != nil {
		return powerReading{}, err
	}
	if ctx.Err() != nil {
		return powerReading{}, ctx.Err()
	}
	if stage == "media" && reading.State == "ok" {
		s.surveys.mu.Lock()
		if s.surveys.current == read {
			read.media[q.IP] = true
		}
		s.surveys.mu.Unlock()
	}
	return reading, nil
}
