// Package cctvguard serializes authenticated camera requests across protocols.
package cctvguard

import (
	"context"
	"errors"
	"net/netip"
	"sync"
)

type gate struct {
	slot    chan struct{}
	blocked bool
	refs    int
}

var gates = struct {
	sync.Mutex
	entries map[string]*gate
}{entries: make(map[string]*gate)}

func key(host string) string {
	if a, e := netip.ParseAddr(host); e == nil {
		return a.Unmap().String()
	}
	return host
}
func entry(ip string) *gate {
	g := gates.entries[ip]
	if g == nil {
		g = &gate{slot: make(chan struct{}, 1)}
		gates.entries[ip] = g
	}
	return g
}
func drop(ip string, g *gate) {
	gates.Lock()
	defer gates.Unlock()
	g.refs--
	if g.refs == 0 && !g.blocked {
		delete(gates.entries, ip)
	}
}
func Acquire(ctx context.Context, host string) (func(), error) {
	ip := key(host)
	gates.Lock()
	g := entry(ip)
	g.refs++
	gates.Unlock()
	select {
	case g.slot <- struct{}{}:
	case <-ctx.Done():
		drop(ip, g)
		return nil, ctx.Err()
	}
	release := func() { <-g.slot; drop(ip, g) }
	gates.Lock()
	blocked := g.blocked
	gates.Unlock()
	if blocked {
		release()
		return nil, errors.New("设备已熔断，请核对凭据和设备锁定状态后手动解除")
	}
	return release, nil
}
func Blocked(host string) bool {
	gates.Lock()
	defer gates.Unlock()
	g := gates.entries[key(host)]
	return g != nil && g.blocked
}

func Trip(host string) { gates.Lock(); defer gates.Unlock(); entry(key(host)).blocked = true }
func Unlock(host string) {
	ip := key(host)
	gates.Lock()
	defer gates.Unlock()
	if g := gates.entries[ip]; g != nil {
		g.blocked = false
		if g.refs == 0 {
			delete(gates.entries, ip)
		}
	}
}
