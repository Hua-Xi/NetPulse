package cctvprov

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type gate struct {
	ch      chan struct{}
	users   int
	blocked bool
}

var locks = struct {
	sync.Mutex
	m map[string]*gate
}{m: make(map[string]*gate)}
var errLocked = errors.New("设备拒绝登录，为防锁号已停止这台设备的请求。请核对凭据和录像机旧通道后再解除")

func getGate(ip string) *gate {
	g := locks.m[ip]
	if g == nil {
		g = &gate{ch: make(chan struct{}, 1)}
		locks.m[ip] = g
	}
	return g
}
func LockedHosts() []string {
	locks.Lock()
	defer locks.Unlock()
	out := []string{}
	for ip, g := range locks.m {
		if g.blocked {
			out = append(out, ip)
		}
	}
	sort.Strings(out)
	return out
}
func Blocked(ip string) bool {
	locks.Lock()
	defer locks.Unlock()
	g := locks.m[ip]
	return g != nil && g.blocked
}
func Trip(ip string) error {
	locks.Lock()
	defer locks.Unlock()
	getGate(ip).blocked = true
	return errLocked
}
func ResetLogin(ip string, confirmed bool) error {
	if !confirmed {
		return errors.New("请先核对密码并确认")
	}
	locks.Lock()
	defer locks.Unlock()
	if g := locks.m[ip]; g != nil {
		if g.users != 0 {
			return errors.New("这台设备还有请求正在结束")
		}
		delete(locks.m, ip)
	}
	return nil
}
func AcquireLogin(ctx context.Context, ip string) (func(), error) {
	locks.Lock()
	g := getGate(ip)
	if g.blocked {
		locks.Unlock()
		return nil, errLocked
	}
	g.users++
	locks.Unlock()
	drop := func() {
		locks.Lock()
		g.users--
		if g.users == 0 && !g.blocked {
			delete(locks.m, ip)
		}
		locks.Unlock()
	}
	select {
	case g.ch <- struct{}{}:
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
	release := func() { <-g.ch; drop() }
	if Blocked(ip) {
		release()
		return nil, errLocked
	}
	return release, nil
}

var lockedReply = regexp.MustCompile("(?i)(\"(?:status|state|error)\"\\s*:\\s*\"locked\"|userlocked|accountlocked|account[ _-]+locked|account[ _-]+is[ _-]+locked|<[^>]*statusstring[^>]*>locked<|notauthorized|failedauthentication|(?:retryloginTime|remainingattempts|remainingloginattempts|retrytimes|remainingtries)[^0-9a-z]{1,12}[01](?:[^0-9]|$))")

func LoginHeadersRejected(get func(string) string) bool {
	for _, k := range []string{"X-Remaining-Login-Attempts", "X-Remaining-Attempts", "X-Login-Attempts-Remaining", "X-Retry-Times"} {
		v := strings.TrimSpace(get(k))
		if v == "" {
			continue
		}
		n, e := strconv.ParseUint(v, 10, 32)
		if e == nil && n <= 1 {
			return true
		}
	}
	return false
}
func LoginRejected(status int, b []byte) bool {
	return status == 423 || strings.EqualFold(strings.TrimSpace(string(b)), "locked") || lockedReply.Match(b)
}

type LoginReport struct {
	Blocked      bool     `json:"blocked"`
	ClockSeconds *int64   `json:"clockSeconds,omitempty"`
	ClockWarning bool     `json:"clockWarning"`
	MACs         []string `json:"macs"`
	Note         string   `json:"note"`
}

func CheckLogin(ctx context.Context, d Device, macs []string) LoginReport {
	r := LoginReport{Blocked: Blocked(d.IP), MACs: []string{}, Note: "检查录像机上的旧通道是否还在用旧密码重连。"}
	seen := map[string]bool{}
	for _, s := range macs {
		parts := strings.Fields(s)
		if len(parts) == 0 {
			continue
		}
		m, e := net.ParseMAC(parts[0])
		if e == nil && !seen[m.String()] {
			r.MACs = append(r.MACs, s)
			seen[m.String()] = true
		}
	}
	sort.Strings(r.MACs)
	u, e := d.Endpoint()
	if e != nil {
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Device time can be publicly readable. Never attach WSSE or answer an HTTP challenge.
	body := "<s:Envelope xmlns:s=\"http://www.w3.org/2003/05/soap-envelope\"><s:Body><GetSystemDateAndTime xmlns=\"" + devNS + "\"/></s:Body></s:Envelope>"
	q, e := http.NewRequestWithContext(ctx, "POST", u.String()+"/onvif/device_service", strings.NewReader(body))
	if e != nil {
		return r
	}
	q.Header.Set("Content-Type", "application/soap+xml")
	res, e := camHTTP.Do(q)
	if e != nil {
		return r
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return r
	}
	dec := xml.NewDecoder(io.LimitReader(res.Body, 65536))
	for {
		t, e := dec.Token()
		if e != nil {
			return r
		}
		if s, ok := t.(xml.StartElement); ok && s.Name.Local == "UTCDateTime" {
			var v struct {
				Time struct{ Hour, Minute, Second int }
				Date struct{ Year, Month, Day int }
			}
			if dec.DecodeElement(&v, &s) != nil || v.Date.Year < 1970 || v.Date.Month < 1 || v.Date.Month > 12 || v.Date.Day < 1 || v.Date.Day > 31 {
				return r
			}
			diff := int64(time.Since(time.Date(v.Date.Year, time.Month(v.Date.Month), v.Date.Day, v.Time.Hour, v.Time.Minute, v.Time.Second, 0, time.UTC)).Seconds())
			r.ClockSeconds = &diff
			r.ClockWarning = diff > 300 || diff < -300
			return r
		}
	}
}
func authPayload(body []byte) bool { return bytes.Contains(body, []byte("UsernameToken")) }
