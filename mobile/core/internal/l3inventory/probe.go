package l3inventory

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"netpulse.mobile/internal/discovery"
	oui "netpulse.mobile/internal/oui"
)

func lookupVendor(mac string) string { return oui.LookupVendor(mac) }

var checkPorts = []int{80, 443, 554, 8000, 8080, 8443, 37777, 22, 23, 445, 3389, 9100}

func observe(parent context.Context, ip netip.Addr, source string) Device {
	return observePorts(parent, ip, source, checkPorts, false)
}
func observePorts(parent context.Context, ip netip.Addr, source string, ports []int, surveillance bool) Device {
	var d Device
	d.IP = ip.String()
	ctx, cancel := context.WithTimeout(parent, 800*time.Millisecond)
	defer cancel()
	portCtx, stopPorts := context.WithTimeout(ctx, 550*time.Millisecond)
	defer stopPorts()
	var wg sync.WaitGroup
	var lock sync.Mutex
	for _, port := range ports {
		wg.Add(1)
		go func(port int) {
			defer wg.Done()
			dial := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(source)}}
			start := time.Now()
			conn, err := dial.DialContext(portCtx, "tcp4", net.JoinHostPort(d.IP, strconv.Itoa(port)))
			elapsed := max(1, time.Since(start).Milliseconds())
			if err != nil && !errors.Is(err, syscall.ECONNREFUSED) {
				return
			}
			lock.Lock()
			defer lock.Unlock()
			if err == nil {
				conn.Close()
				d.Open = append(d.Open, port)
			}
			if d.RTT == 0 || elapsed < d.RTT {
				d.RTT = elapsed
			}
		}(port)
	}
	wg.Wait()
	sort.Ints(d.Open)
	if (d.RTT == 0 && !surveillance) || parent.Err() != nil {
		return d
	}
	if d.RTT > 0 {
		d.Evidence = []string{"L3-TCP"}
	}
	baseline(&d)
	var endpoints []string
	var onvif []discovery.Device
	var name, mac, group string
	var certificates [2]*TLSIdentity
	var smb *SMBIdentity
	var icons [4]fingerprintHint
	var services Device
	services.IP, services.Open = d.IP, d.Open
	wg.Add(3)
	go func() { defer wg.Done(); serviceInfo(ctx, &services, source) }()
	for i, port := range [...]int{443, 8443} {
		if slices.Contains(d.Open, port) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				certificates[i] = readCertificate(ctx, d.IP, source, port)
			}()
		}
	}
	if slices.Contains(d.Open, 445) {
		wg.Add(1)
		go func() { defer wg.Done(); smb = readSMBIdentity(ctx, d.IP, source) }()
	}
	for i, port := range [...]int{80, 8080, 8000, 443} {
		if slices.Contains(d.Open, port) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				icons[i] = matchFavicon(readFavicon(ctx, d.IP, source, port))
			}()
		}
	}
	go func() {
		defer wg.Done()
		q := discovery.InventoryONVIFProbe()
		if len(q) > 0 {
			raw := udpRead(ctx, source, ip, 3702, q)
			onvif = discovery.Parse("ONVIF", raw, ip.String())
			endpoints = serviceURLs(raw, ip)
		}
	}()
	go func() {
		defer wg.Done()
		if surveillance {
			return
		}
		q := nbQuery()
		if q != nil {
			name, mac, group = nbStatus(udpRead(ctx, source, ip, 137, q), binary.BigEndian.Uint16(q))
		}
	}()
	wg.Wait()
	if mac != "" {
		d.Name, d.MAC = name, mac
		d.Vendor = lookupVendor(mac)
		d.Evidence = append(d.Evidence, "L3-NBNS")
		if group != "" {
			d.Interface = group
		}
	}
	for _, dev := range onvif {
		if dev.IP == d.IP {
			d.Name, d.URLs = dev.Model, endpoints
			d.Model, d.Serial = dev.Model, dev.Serial
			d.Kind = dev.Kind
			d.Activation = dev.Activation
			if dev.Vendor != "" {
				d.Vendor = dev.Vendor
			}
			d.Evidence = append(d.Evidence, "L3-ONVIF")
			break
		}
	}
	d.Services = services.Services
	for _, hint := range d.Services {
		applyHint(&d, hint)
	}
	cert := certificates[0]
	if cert == nil {
		cert = certificates[1]
	}
	var icon fingerprintHint
	for _, match := range icons {
		if match.vendor != "" {
			icon = match
			break
		}
	}
	applyFingerprint(&d, cert, smb, icon)
	return d
}
func udpRead(ctx context.Context, source string, ip netip.Addr, port int, q []byte) []byte {
	dial := net.Dialer{LocalAddr: &net.UDPAddr{IP: net.ParseIP(source)}}
	c, e := dial.DialContext(ctx, "udp4", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if e != nil {
		return nil
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	c.SetDeadline(deadline)
	if _, e = c.Write(q); e != nil {
		return nil
	}
	buf := make([]byte, 32769)
	n, e := c.Read(buf)
	if e != nil || n > 32768 {
		return nil
	}
	return buf[:n]
}
func nbQuery() []byte {
	b := make([]byte, 50)
	if _, e := rand.Read(b[:2]); e != nil {
		return nil
	}
	b[5] = 1
	b[12] = 32
	copy(b[13:45], "CK"+strings.Repeat("A", 30))
	b[47] = 0x21
	b[49] = 1
	return b
}
func skipDNSName(b []byte, i int) int {
	for i < len(b) {
		n := int(b[i])
		i++
		if n == 0 {
			return i
		}
		if n&0xc0 == 0xc0 && i < len(b) && int(n&63)*256+int(b[i]) < len(b) {
			return i + 1
		}
		if n > 63 || i+n > len(b) {
			return -1
		}
		i += n
	}
	return -1
}

// NBSTAT carries the unit ID immediately after the counted 18-byte name records.
func nbStatus(b []byte, id uint16) (string, string, string) {
	if len(b) < 12 || binary.BigEndian.Uint16(b) != id || b[2]&0x80 == 0 || b[3]&15 != 0 || binary.BigEndian.Uint16(b[6:]) == 0 {
		return "", "", ""
	}
	i := 12
	for j := 0; j < int(binary.BigEndian.Uint16(b[4:])); j++ {
		i = skipDNSName(b, i)
		if i < 0 || i+4 > len(b) {
			return "", "", ""
		}
		i += 4
	}
	i = skipDNSName(b, i)
	if i < 0 || i+10 > len(b) || binary.BigEndian.Uint16(b[i:]) != 0x21 || binary.BigEndian.Uint16(b[i+2:]) != 1 {
		return "", "", ""
	}
	end := i + 10 + int(binary.BigEndian.Uint16(b[i+8:]))
	i += 10
	if end > len(b) || i >= end {
		return "", "", ""
	}
	n := int(b[i])
	i++
	if i+18*n+6 > end {
		return "", "", ""
	}
	var name, group string
	for j := 0; j < n; j++ {
		s := strings.TrimSpace(string(b[i : i+15]))
		if s != "" && strings.IndexFunc(s, func(r rune) bool { return r < 32 || r > 126 }) < 0 && b[i+15] == 0 {
			if b[i+16]&0x80 != 0 {
				group = s
			} else {
				name = s
			}
		}
		i += 18
	}
	mac := b[i : i+6]
	if mac[0]&1 != 0 || bytes.Equal(mac, make([]byte, 6)) {
		return "", "", ""
	}
	return name, net.HardwareAddr(mac).String(), group
}
