package ai

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

func answerDialer(endpoint *url.URL) func(context.Context, string, string) (net.Conn, error) {
	dial := (&net.Dialer{Timeout: 5 * time.Second}).DialContext
	route, token := os.Getenv("NETPULSE_AI_ROUTE"), os.Getenv("NETPULSE_AI_ROUTE_TOKEN")
	proxy, err := netip.ParseAddrPort(route)
	secret, secretErr := hex.DecodeString(token)
	host := endpoint.Hostname()
	ip, _ := netip.ParseAddr(host)
	if endpoint.Scheme != "https" || strings.HasSuffix(host, ".local") ||
		ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		err != nil || !proxy.Addr().IsLoopback() || proxy.Port() == 0 || secretErr != nil || len(secret) != 24 {
		return dial
	}
	return func(ctx context.Context, protocol, addr string) (net.Conn, error) {
		conn, err := dial(ctx, "tcp4", route)
		if err != nil {
			return nil, err
		}
		limit := time.Now().Add(10 * time.Second)
		if deadline, ok := ctx.Deadline(); ok && deadline.Before(limit) {
			limit = deadline
		}
		if err = conn.SetDeadline(limit); err != nil {
			conn.Close()
			return nil, err
		}
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		req := &http.Request{Method: http.MethodConnect, URL: &url.URL{Host: addr}, Host: addr, Header: http.Header{}}
		req.Header.Set("X-NetPulse-Route-Token", token)
		if err = req.Write(conn); err != nil {
			stop()
			conn.Close()
			return nil, err
		}
		resp, err := http.ReadResponse(bufio.NewReaderSize(conn, 1024), req)
		if !stop() || err != nil {
			conn.Close()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			conn.Close()
			if resp.StatusCode == http.StatusServiceUnavailable {
				return dial(ctx, protocol, addr)
			}
			return nil, errors.New("AI 网络出口连接失败")
		}
		if err = conn.SetDeadline(time.Time{}); err != nil {
			conn.Close()
			return nil, err
		}
		return conn, nil
	}
}
