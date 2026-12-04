package ghostloss

import (
	"context"
	"errors"
	"math"
	"net/netip"
	"netpulse.mobile/internal/networkinput"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"netpulse.mobile/internal/network"
)

const maxBatch = 24

func BatchTargets(raw string) ([]netip.Addr, error) {
	if len(raw) > 4096 {
		return nil, errors.New("地址列表过长")
	}
	var out []netip.Addr
	seen := map[netip.Addr]bool{}
	for _, token := range strings.FieldsFunc(networkinput.Normalize(raw), func(c rune) bool { return unicode.IsSpace(c) || c == ',' || c == '，' }) {
		first, last, span := strings.Cut(token, "-")
		start, err := netip.ParseAddr(first)
		if err != nil || start.Zone() != "" {
			return nil, errors.New("仅填写 IP 地址或 IPv4 连续段")
		}
		start = start.Unmap()
		end := start
		if span {
			if !start.Is4() {
				return nil, errors.New("连续段仅支持 IPv4")
			}
			if number, err := strconv.ParseUint(last, 10, 8); err == nil {
				octets := start.As4()
				octets[3] = byte(number)
				end = netip.AddrFrom4(octets)
			} else if end, err = netip.ParseAddr(last); err != nil || !end.Is4() {
				return nil, errors.New("连续段格式无效，示例 192.168.2.10-30")
			}
			if end.Less(start) {
				return nil, errors.New("连续段结束地址须大于或等于起始地址")
			}
		}
		for ip := start; ; ip = ip.Next() {
			if ip.IsUnspecified() || ip.IsMulticast() || ip.String() == "255.255.255.255" {
				return nil, errors.New("请选择单播 IP 地址")
			}
			if !seen[ip] {
				if len(out) == maxBatch {
					return nil, errors.New("批量长 Ping 最多 24 台设备")
				}
				seen[ip] = true
				out = append(out, ip)
			}
			if ip == end {
				break
			}
		}
	}
	if len(out) == 0 {
		return nil, errors.New("请输入至少一个 IP 地址")
	}
	return out, nil
}

type BatchRow struct {
	IP       string  `json:"ip"`
	Status   string  `json:"status"`
	Current  float64 `json:"current"`
	Average  float64 `json:"average"`
	Received int     `json:"received"`
	Lost     int     `json:"lost"`
	LossRate float64 `json:"lossRate"`
	LastLoss int64   `json:"lastLoss"`
	total    float64
}

func (r *BatchRow) add(value network.ProbeResult, at time.Time) {
	switch {
	case value.Online:
		r.Status, r.Current = "online", math.Round(value.MS*100)/100
		r.Received++
		r.total += value.MS
		r.Average = math.Round(r.total/float64(r.Received)*100) / 100
	case value.Unavailable:
		r.Status, r.Current = "unavailable", 0
		return
	default:
		r.Status, r.Current = "lost", 0
		r.Lost++
		r.LastLoss = at.UnixMilli()
	}
	r.LossRate = math.Round(float64(r.Lost)*1000/float64(r.Lost+r.Received)) / 10
}

type BatchStatus struct {
	StartedAt int64      `json:"startedAt,omitempty"`
	Rounds    int        `json:"rounds"`
	Running   bool       `json:"running"`
	Rows      []BatchRow `json:"rows"`
}

type Batch struct {
	mu     sync.Mutex
	stop   context.CancelFunc
	done   chan struct{}
	status BatchStatus
	closed bool
}

func (b *Batch) Start(input string) error {
	targets, err := BatchTargets(input)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.stop != nil {
		return errors.New("批量长 Ping 已在运行或正在停止")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	b.stop = cancel
	b.done = make(chan struct{})
	b.status = BatchStatus{StartedAt: time.Now().UnixMilli(), Running: true, Rows: make([]BatchRow, len(targets))}
	for i, ip := range targets {
		b.status.Rows[i] = BatchRow{IP: ip.String(), Status: "waiting"}
	}
	go b.run(ctx, targets)
	return nil
}

func (b *Batch) run(ctx context.Context, targets []netip.Addr) {
	defer func() {
		b.mu.Lock()
		b.status.Running = false
		b.stop()
		b.stop = nil
		close(b.done)
		b.mu.Unlock()
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for ctx.Err() == nil {
		results := make([]network.ProbeResult, len(targets))
		var workers sync.WaitGroup
		for i, target := range targets {
			workers.Add(1)
			go func(i int, target netip.Addr) {
				defer workers.Done()
				results[i] = network.PingIP(ctx, target)
			}(i, target)
		}
		workers.Wait()
		if ctx.Err() != nil {
			return
		}
		b.mu.Lock()
		at := time.Now()
		b.status.Rounds++
		for i, result := range results {
			b.status.Rows[i].add(result, at)
		}
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (b *Batch) Status() BatchStatus {
	b.mu.Lock()
	status := b.status
	status.Rows = append([]BatchRow{}, status.Rows...)
	b.mu.Unlock()
	sort.SliceStable(status.Rows, func(i, j int) bool {
		a, c := status.Rows[i], status.Rows[j]
		if (a.Status == "lost") != (c.Status == "lost") {
			return a.Status == "lost"
		}
		return a.Lost > c.Lost
	})
	return status
}

func (b *Batch) Stop() {
	b.mu.Lock()
	if b.stop != nil {
		b.stop()
	}
	b.mu.Unlock()
}

func (b *Batch) Close() {
	b.mu.Lock()
	b.closed = true
	done := b.done
	if b.stop != nil {
		b.stop()
	}
	b.mu.Unlock()
	if done != nil {
		<-done
	}
}
