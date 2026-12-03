// SPDX-License-Identifier: GPL-3.0-only
package api

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/netip"
	"netpulse.mobile/internal/packetdiag"
	"netpulse.mobile/internal/rootprobe"
	"os"
	"sync"
	"time"
)

const captureWindow = 2000
const captureByteLimit = 2 << 20

type captureRow struct {
	Number      int    `json:"number"`
	At          int64  `json:"at"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Length      int    `json:"length"`
}
type captureWindowView struct {
	Diagnosis *packetdiag.Report `json:"diagnosis,omitempty"`
	Frames    int                `json:"frames"`
	Bytes     int                `json:"bytes"`
	Rows      []captureRow       `json:"rows"`
}
type captureArchive struct {
	diagnosis   *packetdiag.Analyzer
	finished    time.Time
	generation  uint64
	mu          sync.Mutex
	file        *os.File
	revision    uint64
	count, size int
	ring        [captureWindow]captureRow
}

func (a *captureArchive) begin(dir string, revision uint64) error {
	return a.beginWithScope(dir, revision, 0, netip.Prefix{})
}
func (a *captureArchive) beginWithScope(dir string, revision, generation uint64, prefix netip.Prefix) error {
	f, err := os.CreateTemp(dir, ".netpulse-capture-*.pcapng")
	if err != nil {
		return err
	}
	// The kernel keeps this private inode until its last descriptor is closed,
	// including on process death. There is no startup cleanup race with another core.
	if err = os.Remove(f.Name()); err != nil {
		f.Close()
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file != nil {
		a.file.Close()
	}
	a.revision = revision
	a.generation = generation
	a.diagnosis = rootprobe.NewDiagnosis(prefix)
	a.finished = time.Time{}
	a.file = f
	a.count = 0
	a.size = 0
	a.ring = [captureWindow]captureRow{}
	return nil
}
func (a *captureArchive) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file != nil {
		a.file.Close()
		a.file = nil
	}
	a.ring = [captureWindow]captureRow{}
	a.size = 0
	a.count = 0
	a.revision = 0
	a.diagnosis = nil
	a.generation = 0
}
func describeCaptureFrame(b []byte, wire int, at int64) captureRow {
	row := captureRow{At: at, Length: wire, Protocol: "以太网"}
	if len(b) < 14 {
		return row
	}
	row.Source = net.HardwareAddr(b[6:12]).String()
	row.Destination = net.HardwareAddr(b[:6]).String()
	typ := binary.BigEndian.Uint16(b[12:])
	b = b[14:]
	for (typ == 0x8100 || typ == 0x88a8) && len(b) >= 4 {
		typ = binary.BigEndian.Uint16(b[2:4])
		b = b[4:]
	}
	var protocol byte
	switch typ {
	case 0x0800:
		row.Protocol = "IPv4"
		if len(b) < 20 || b[0]>>4 != 4 {
			return row
		}
		row.Source = net.IP(b[12:16]).String()
		row.Destination = net.IP(b[16:20]).String()
		protocol = b[9]
	case 0x86dd:
		row.Protocol = "IPv6"
		if len(b) < 40 || b[0]>>4 != 6 {
			return row
		}
		row.Source = net.IP(b[8:24]).String()
		row.Destination = net.IP(b[24:40]).String()
		protocol = b[6]
	case 0x0806:
		row.Protocol = "ARP"
		return row
	default:
		return row
	}
	switch protocol {
	case 6:
		row.Protocol = "TCP"
	case 17:
		row.Protocol = "UDP"
	case 1, 58:
		row.Protocol = "ICMP"
	}
	return row
}
func (a *captureArchive) appendBlock(raw []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file == nil || a.size+len(raw) > captureByteLimit {
		return errors.New("抓包记录已关闭或达到大小上限")
	}
	le := binary.LittleEndian
	var row captureRow
	if a.size == 0 {
		if len(raw) != 48 || le.Uint32(raw) != 0x0a0d0d0a || le.Uint32(raw[28:]) != 1 {
			return errors.New("抓包头格式错误")
		}
	} else {
		if len(raw) < 32 || le.Uint32(raw) != 6 || uint64(le.Uint32(raw[4:])) != uint64(len(raw)) || le.Uint32(raw[len(raw)-4:]) != le.Uint32(raw[4:]) {
			return errors.New("抓包分块格式错误")
		}
		n := le.Uint32(raw[20:])
		if n > 65535 || len(raw) != 32+int((n+3)&^3) {
			return errors.New("抓包帧长度不符")
		}
		us := uint64(le.Uint32(raw[12:]))<<32 | uint64(le.Uint32(raw[16:]))
		row = describeCaptureFrame(raw[28:28+int(n)], int(le.Uint32(raw[24:])), int64(us/1000))
		row.Number = a.count + 1
		if a.diagnosis != nil {
			a.diagnosis.Observe(raw[28:28+int(n)], time.UnixMicro(int64(us)))
		}
	}
	n, err := a.file.Write(raw)
	if err != nil {
		return err
	}
	if n != len(raw) {
		return io.ErrShortWrite
	}
	a.size += n
	if row.Number > 0 {
		a.ring[a.count%captureWindow] = row
		a.count++
	}
	return nil
}
func (a *captureArchive) view(revision uint64, after int) captureWindowView {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := captureWindowView{Rows: []captureRow{}}
	if a.file == nil || a.revision != revision {
		return v
	}
	v.Frames = a.count
	v.Bytes = a.size
	v.Diagnosis = a.reportLocked()
	for i := max(0, after, a.count-captureWindow); i < a.count; i++ {
		v.Rows = append(v.Rows, a.ring[i%captureWindow])
	}
	return v
}
func (a *captureArchive) data(revision uint64) ([]byte, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.file == nil || a.revision != revision || a.size < 48 {
		return nil, errors.New("本次抓包文件已更新或没有可保存的数据")
	}
	return io.ReadAll(io.NewSectionReader(a.file, 0, int64(a.size)))
}

func (a *captureArchive) finish() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.finished = time.Now()
}
func (a *captureArchive) reportLocked() *packetdiag.Report {
	if a.diagnosis == nil || a.count == 0 {
		return nil
	}
	now := a.finished
	if now.IsZero() {
		now = time.Now()
	}
	r := a.diagnosis.Report(now)
	return &r
}
func (a *captureArchive) report(revision uint64) (*packetdiag.Report, uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.revision != revision {
		return nil, 0
	}
	return a.reportLocked(), a.generation
}
