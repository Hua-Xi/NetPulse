package network

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	oui "netpulse.mobile/internal/oui"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Device struct {
	Model             string `json:"model"`
	LinkPort          string `json:"linkPort,omitempty"`
	LinkIPv6          string `json:"linkIPv6,omitempty"`
	MACFromNeighbor   bool   `json:"macFromNeighbor,omitempty"`
	ManagementCheck   string `json:"managementCheck,omitempty"`
	IPConflict        bool   `json:"ipConflict,omitempty"`
	IdentityAmbiguous bool   `json:"identityAmbiguous,omitempty"`
	Kind              string `json:"kind"`
	IP                string `json:"ip"`
	MAC               string `json:"mac"`
	Vendor            string `json:"vendor"`
	Name              string `json:"name"`
	State             string `json:"state"`
	Method            string `json:"method"`
	ManagementURL     string `json:"managementUrl,omitempty"`
	Serial            string `json:"serial"`
	Firmware          string `json:"firmware,omitempty"`
	Mask              string `json:"mask,omitempty"`
	DefaultGateway    string `json:"defaultGateway,omitempty"`
	DHCP              string `json:"dhcp,omitempty"`
	BootTime          string `json:"bootTime,omitempty"`
	Activation        string `json:"activated,omitempty"`
	ResetAbility      string `json:"resetAbility,omitempty"`
	HTTPPort          string `json:"httpPort,omitempty"`
	SDKPort           string `json:"sdkPort,omitempty"`
}
type ScanChanges struct {
	Added   int `json:"added"`
	Missing int `json:"missing"`
}

type Report struct {
	Receipt       string            `json:"receipt,omitempty"`
	BaselineAt    string            `json:"baselineAt,omitempty"`
	ArrivalLabels map[string]string `json:"arrivalLabels,omitempty"`
	Adapter       string            `json:"adapter,omitempty"`
	IP            string            `json:"ip,omitempty"`
	Scope         string            `json:"scope,omitempty"`
	Completed     bool              `json:"completed"`
	Changes       *ScanChanges      `json:"changes,omitempty"`
	Devices       []Device          `json:"devices"`
	Warnings      []string          `json:"warnings"`
}

type ARPNeighbor struct {
	IP, MAC, Interface string
}

func ARPNeighbors() []ARPNeighbor {
	rows, _ := ReadARPNeighbors()
	return rows
}

// ReadARPNeighbors distinguishes an empty cache from restricted Android procfs.
func ReadARPNeighbors() ([]ARPNeighbor, error) {
	f, e := os.Open("/proc/net/arp")
	if e != nil {
		return nil, e
	}
	defer f.Close()
	var out []ARPNeighbor
	s := bufio.NewScanner(f)
	for s.Scan() {
		r := strings.Fields(s.Text())
		if len(r) < 6 {
			continue
		}
		flags, _ := strconv.ParseUint(r[2], 0, 32)
		if flags&2 == 0 {
			continue
		}
		ip := net.ParseIP(r[0])
		mac, e := net.ParseMAC(r[3])
		if ip != nil && e == nil && r[3] != "00:00:00:00:00:00" {
			out = append(out, ARPNeighbor{IP: ip.String(), MAC: mac.String(), Interface: r[5]})
		}
	}
	return out, s.Err()
}

func Neighbors() map[string]string {
	out := map[string]string{}
	for _, neighbor := range ARPNeighbors() {
		out[neighbor.IP] = neighbor.MAC
	}
	return out
}

const scanTimeout = 55 * time.Second
const reviewInterval = 180 * time.Millisecond

func Scan(ctx context.Context, cidr string) (Report, error) {
	return ScanWithKnown(ctx, cidr, nil)
}

func ScanWithKnown(ctx context.Context, cidr string, knownIPs []string) (Report, error) {
	return scanWithKnown(ctx, cidr, Interface{}, knownIPs, probeAddrWithTiming, Neighbors)
}

// ScanOnLink uses the selected local address for both scan passes and the
// selected interface for neighbor evidence. The caller validates the link.
func ScanOnLink(ctx context.Context, cidr string, knownIPs []string, link Interface) (Report, error) {
	probe := func(ctx context.Context, addr net.IPAddr, port int, timing probeTiming) ProbeResult {
		return probeFrom(ctx, addr, port, timing, link.IP)
	}
	neighbors := func() map[string]string {
		out := map[string]string{}
		for _, n := range ARPNeighbors() {
			if n.Interface == link.Name {
				out[n.IP] = n.MAC
			}
		}
		return out
	}
	r, err := scanWithKnown(ctx, cidr, link, knownIPs, probe, neighbors)
	r.Adapter, r.IP = link.Name, link.IP
	return r, err
}

func managementCheck(v ProbeResult) string {
	if !v.Online || (v.Method != "TCP/80" && v.Method != "TCP/443" && v.Method != "TCP/8000") {
		return ""
	}
	if v.Detail == "端口已连接" || v.Detail == "主机回应，端口拒绝连接" {
		return v.Method + " " + v.Detail
	}
	return ""
}

// A last-octet range is local to the chosen LAN interface. Enumerate exactly
// its endpoints instead of rounding up to a larger prefix.
func scanBounds(raw string, link Interface) (netip.Addr, int, string, error) {
	raw = strings.TrimSpace(networkinput.Normalize(raw))
	if left, right, ok := strings.Cut(raw, "-"); ok {
		first, err := netip.ParseAddr(left)
		last, endErr := strconv.ParseUint(right, 10, 8)
		if err != nil || !first.Is4() || endErr != nil || strconv.FormatUint(last, 10) != right {
			return netip.Addr{}, 0, "", errors.New("请按起始地址和结束尾号填写，如 10.10.20.1-50")
		}
		octets := first.As4()
		count := int(last) - int(octets[3]) + 1
		octets[3] = byte(last)
		ownIP, err := netip.ParseAddr(link.IP)
		onLink := netip.PrefixFrom(ownIP, link.Prefix)
		if count < 1 || link.Name == "" || err != nil || link.Prefix < 1 || !ownIP.Is4() ||
			!(first.IsPrivate() || first.IsLinkLocalUnicast()) || !onLink.Contains(first) || !onLink.Contains(netip.AddrFrom4(octets)) {
			return netip.Addr{}, 0, "", errors.New("起止地址须顺序填写，且在所选网卡当前的本地网段内")
		}
		return first, count, raw, nil
	}
	p, err := netip.ParsePrefix(raw)
	if err != nil || !p.Addr().Is4() || p.Bits() < 22 || p.Addr().IsMulticast() || p.Addr().IsUnspecified() {
		return netip.Addr{}, 0, "", errors.New("请输入 IPv4 网段，单次最多 1024 个地址（/22），或输入本地尾号范围")
	}
	p = p.Masked()
	count := 1 << (32 - p.Bits())
	first := p.Addr()
	if p.Bits() <= 30 {
		first = first.Next()
		count -= 2
	}
	return first, count, p.String(), nil
}

func scanWithKnown(ctx context.Context, cidr string, link Interface, knownIPs []string,
	probe func(context.Context, net.IPAddr, int, probeTiming) ProbeResult,
	readNeighbors func() map[string]string,
) (Report, error) {
	first, count, scope, err := scanBounds(cidr, link)
	if err != nil {
		return Report{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	r := Report{Scope: scope, Devices: make([]Device, 0, count), Warnings: []string{}}
	hosts := make([]netip.Addr, count)
	for i, ip := 0, first; i < count; i, ip = i+1, ip.Next() {
		hosts[i] = ip
	}
	devices := make([]Device, count)
	runScanPass(ctx, count, 32, func(i int) {
		ip := hosts[i]
		v := probe(ctx, net.IPAddr{IP: ip.AsSlice()}, 0, quickProbeTiming)
		d := Device{IP: ip.String(), State: "unknown", Method: v.Method, ManagementCheck: managementCheck(v)}
		if v.Online {
			d.State = "online"
		}
		devices[i] = d
	})

	known := make(map[string]bool)
	for _, raw := range knownIPs {
		if ip, err := netip.ParseAddr(strings.TrimSpace(raw)); err == nil && ip.Unmap().Compare(first) >= 0 && ip.Unmap().Compare(hosts[count-1]) <= 0 {
			known[ip.Unmap().String()] = true
		}
	}
	neighbors := readNeighbors()
	var review, neighborsOnly []int
	for i := range devices {
		d := &devices[i]
		if d.IP == "" {
			continue
		}
		if m := neighbors[d.IP]; m != "" {
			d.MAC = m
			d.MACFromNeighbor = true
			// An IP probe and an ARP cache entry do not establish device identity.
			d.IdentityAmbiguous = true
			d.Vendor = oui.LookupVendor(m)
			if d.State != "online" {
				d.State = "neighbor"
				d.Method = "邻居表缓存"
			}
		}
		if d.State == "online" {
			continue
		}
		if known[d.IP] {
			review = append(review, i)
		} else if d.State == "neighbor" {
			neighborsOnly = append(neighborsOnly, i)
		}
	}
	review = append(review, neighborsOnly...)
	reviewed := make([]bool, len(review))
	runScanPass(ctx, len(review), 8, func(i int) {
		index := review[i]
		d := &devices[index]
		probeTarget := net.IPAddr{IP: hosts[index].AsSlice()}
		for attempt := 0; attempt < 2; attempt++ {
			v := probe(ctx, probeTarget, 0, reviewProbeTiming)
			if v.Online {
				d.State = "online"
				d.Method = v.Method + "（复核）"
				d.ManagementCheck = managementCheck(v)
				reviewed[i] = true
				return
			}
			if ctx.Err() != nil || (attempt == 0 && !waitForReview(ctx)) {
				return
			}
		}
		if known[d.IP] {
			d.State = "flapping"
			d.Method = "两次复核未响应"
		}
		reviewed[i] = true
	})
	for _, d := range devices {
		if d.IP != "" {
			r.Devices = append(r.Devices, d)
		}
	}
	r.Completed = ctx.Err() == nil
	if !r.Completed {
		r.Warnings = append(r.Warnings, "探测时间到，仅展示已完成地址")
		remaining := 0
		for _, done := range reviewed {
			if !done {
				remaining++
			}
		}
		if remaining > 0 {
			r.Warnings = append(r.Warnings, fmt.Sprintf("%d 台设备未完成复核，可单独复测", remaining))
		}
	}
	return r, nil
}

func runScanPass(ctx context.Context, count, limit int, work func(int)) {
	jobs := make(chan int)
	var workers sync.WaitGroup
	for i := 0; i < min(count, limit); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				work(i)
			}
		}()
	}
send:
	for i := 0; i < count; i++ {
		select {
		case <-ctx.Done():
			break send
		case jobs <- i:
		}
	}
	close(jobs)
	workers.Wait()
}

func waitForReview(ctx context.Context) bool {
	timer := time.NewTimer(reviewInterval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return ctx.Err() == nil
	}
}
