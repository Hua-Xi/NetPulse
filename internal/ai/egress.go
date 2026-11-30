package ai

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"netpulse/internal/envcheck"
)

type networkPath struct {
	name   string
	index  int
	v4, v6 net.IP
	dns    []string
}

var errNoInterface = errors.New("选定的 AI 出口网卡未连接或没有可用地址，请重新选择")

func networkPaths(selected string) ([]networkPath, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	paths := []networkPath{}
	indices := []int{}
	for _, nic := range ifaces {
		if nic.Flags&net.FlagUp == 0 || nic.Flags&net.FlagLoopback != 0 || (selected != "" && nic.Name != selected) {
			continue
		}
		addrs, err := nic.Addrs()
		if err != nil {
			continue
		}
		p := networkPath{name: nic.Name, index: nic.Index}
		for _, addr := range addrs {
			ip, _, err := net.ParseCIDR(addr.String())
			if err != nil || !ip.IsGlobalUnicast() {
				continue
			}
			if ip.To4() != nil {
				if p.v4 == nil {
					p.v4 = ip.To4()
				}
			} else if p.v6 == nil {
				p.v6 = ip
			}
		}
		if p.v4 != nil || p.v6 != nil {
			paths = append(paths, p)
			indices = append(indices, nic.Index)
		}
	}
	if selected != "" && len(paths) == 0 {
		return nil, errNoInterface
	}
	dns := envcheck.InterfaceDNS(indices)
	for i := range paths {
		paths[i].dns = dns[paths[i].index]
	}
	return paths, nil
}

func InterfaceNames() ([]string, error) {
	paths, err := networkPaths("")
	names := make([]string, 0, len(paths))
	for _, p := range paths {
		names = append(names, p.name)
	}
	sort.Strings(names)
	return names, err
}

func (p networkPath) resolver() *net.Resolver {
	if len(p.dns) == 0 {
		return net.DefaultResolver
	}
	var seq atomic.Uint32
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		start := seq.Add(1) - 1
		var last error
		for i := range p.dns {
			s := p.dns[(int(start)%len(p.dns)+i)%len(p.dns)]
			ip := net.ParseIP(s)
			if ip == nil {
				continue
			}
			src := p.v6
			if ip.To4() != nil {
				src = p.v4
			}
			if src == nil {
				continue
			}
			if ip.IsLinkLocalUnicast() {
				s += "%" + p.name
			}
			d := net.Dialer{}
			if strings.HasPrefix(network, "tcp") {
				d.LocalAddr = &net.TCPAddr{IP: src}
			} else {
				d.LocalAddr = &net.UDPAddr{IP: src}
			}
			pinInterface(&d, p.index)
			c, e := d.DialContext(ctx, network, net.JoinHostPort(s, "53"))
			if e == nil {
				return c, nil
			}
			last = e
		}
		if last == nil {
			last = errors.New("网卡没有可用的 DNS 地址")
		}
		return nil, last
	}}
}

type dialAttempt func(context.Context) (net.Conn, error)

// Only the winning socket is handed to net/http. Losing attempts never see an
// HTTP request or API key, and every opened socket has one owner.
func raceConnections(ctx context.Context, attempts []dialAttempt, stagger time.Duration) (net.Conn, error) {
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() { cancel(); wg.Wait() }()
	type result struct {
		c   net.Conn
		err error
	}
	results := make(chan result)
	for i, attempt := range attempts {
		wg.Add(1)
		go func(i int, try dialAttempt) {
			defer wg.Done()
			if i > 0 {
				// Give the normal route a head start. A machine with many virtual
				// adapters must not have to wait seconds for its hotspot.
				delay := time.NewTimer(time.Duration(min(i, 4)) * stagger)
				defer delay.Stop()
				select {
				case <-ctx.Done():
					return
				case <-delay.C:
				}
			}
			c, err := try(ctx)
			select {
			case results <- result{c, err}:
			case <-ctx.Done():
				if c != nil {
					c.Close()
				}
			}
		}(i, attempt)
	}
	last := errors.New("没有可用的 AI 出口")
	for range attempts {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case r := <-results:
			if err := ctx.Err(); err != nil {
				if r.c != nil {
					r.c.Close()
				}
				return nil, err
			}
			if r.err == nil {
				return r.c, nil
			}
			if r.c != nil {
				r.c.Close()
			}
			last = r.err
		}
	}
	return nil, last
}

func routedTransport(req *http.Request, selected string) (*http.Transport, error) {
	ctx := req.Context()
	paths, err := networkPaths(selected)
	if err != nil && selected != "" {
		return nil, err
	}
	base := http.DefaultTransport.(*http.Transport).Clone()
	proxy, err := http.ProxyFromEnvironment(req)
	if err != nil {
		return nil, errors.New("AI 接口的代理地址无效")
	}
	// net/http may detach its dial context from request cancellation for
	// connection pooling. This transport belongs to exactly one request.
	dial := func(network, address string, secure bool) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		attempts := []dialAttempt{}
		add := func(d net.Dialer, network string) {
			attempts = append(attempts, func(attemptCtx context.Context) (net.Conn, error) {
				c, err := d.DialContext(attemptCtx, network, address)
				if err != nil || !secure {
					return c, err
				}
				config := &tls.Config{}
				if base.TLSClientConfig != nil {
					config = base.TLSClientConfig.Clone()
				}
				config.ServerName = host
				if proxy != nil {
					config.NextProtos = nil
				} // CONNECT uses HTTP/1.1.
				verified := tls.Client(c, config)
				if err := verified.HandshakeContext(attemptCtx); err != nil {
					c.Close()
					return nil, err
				}
				return verified, nil
			})
		}
		if selected == "" {
			add(net.Dialer{}, network)
		}
		local := strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
		if !local {
			for _, path := range paths {
				resolver := path.resolver()
				for _, ip := range []net.IP{path.v4, path.v6} {
					if ip == nil {
						continue
					}
					family := "tcp6"
					if ip.To4() != nil {
						family = "tcp4"
					}
					if network != "tcp" && network != family {
						continue
					}
					d := net.Dialer{LocalAddr: &net.TCPAddr{IP: ip}, Resolver: resolver}
					pinInterface(&d, path.index)
					add(d, family)
				}
			}
		}
		if local && selected != "" {
			return nil, errors.New("本机 API 或本机代理请使用自动出口")
		}
		return raceConnections(ctx, attempts, 150*time.Millisecond)
	}
	base.DialContext = func(_ context.Context, network, address string) (net.Conn, error) {
		return dial(network, address, false)
	}
	base.DialTLSContext = func(_ context.Context, network, address string) (net.Conn, error) {
		return dial(network, address, true)
	}
	return base, nil
}
