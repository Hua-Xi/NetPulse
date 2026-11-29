//go:build windows

package toolbox

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"net"
	"os"
	"path/filepath"
	"sort"
	"unsafe"
)

func LocalHosts() ([]Mapping, error) {
	sys, e := windows.GetSystemDirectory()
	if e != nil {
		return nil, e
	}
	f, e := os.Open(filepath.Join(sys, "drivers", "etc", "hosts"))
	if e != nil {
		return nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if st.Size() > 2<<20 {
		return nil, errors.New("Hosts 文件超过 2 MiB")
	}
	return Hosts(f)
}
func LocalPorts(ctx context.Context) ([]Port, error) {
	s, e := portRows(ctx, tcpListeners)
	if e != nil {
		return nil, e
	}
	out := make([]Port, 0, len(s))
	for _, v := range s {
		out = append(out, v.PortInfo)
	}
	return out, nil
}
func ActiveSockets(ctx context.Context) ([]Socket, error) { return portRows(ctx, tcpEstablished) }

type socketView int

const (
	tcpListeners socketView = iota
	tcpEstablished
	tcpAll
)

func AllSockets(ctx context.Context) ([]Socket, error) { return portRows(ctx, tcpAll) }
func portRows(ctx context.Context, view socketView) ([]Socket, error) {
	names := map[int]string{}
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e == nil {
		defer windows.CloseHandle(snap)
		var p windows.ProcessEntry32
		p.Size = uint32(unsafe.Sizeof(p))
		for e = windows.Process32First(snap, &p); e == nil; e = windows.Process32Next(snap, &p) {
			names[int(p.ProcessID)] = windows.UTF16ToString(p.ExeFile[:])
		}
	}
	dll := windows.NewLazySystemDLL("iphlpapi.dll")
	out := []Socket{}
	for _, x := range []struct {
		name, proc            string
		family, cls           uintptr
		size, addr, port, pid int
	}{{"TCP", "GetExtendedTcpTable", 2, 3, 24, 4, 8, 20}, {"UDP", "GetExtendedUdpTable", 2, 1, 12, 0, 4, 8}, {"TCP6", "GetExtendedTcpTable", 23, 3, 56, 0, 20, 52}, {"UDP6", "GetExtendedUdpTable", 23, 1, 28, 0, 20, 24}} {
		if x.cls == 3 {
			switch view {
			case tcpEstablished:
				x.cls = 4
			case tcpAll:
				x.cls = 5
			}
		}
		buf := make([]byte, 4096)
		for tries := 0; ; tries++ {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			sz := uint32(len(buf))
			r, _, _ := dll.NewProc(x.proc).Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&sz)), 1, x.family, x.cls, 0)
			if r == 50 {
				break
			}
			if r == 122 && sz > uint32(len(buf)) && sz <= 16<<20 && tries < 5 {
				buf = make([]byte, sz)
				continue
			}
			if r != 0 {
				return nil, fmt.Errorf("%s 返回 %d", x.name, r)
			}
			if sz < 4 || sz > uint32(len(buf)) {
				return nil, errors.New("端口表长度异常")
			}
			n := int(binary.LittleEndian.Uint32(buf))
			if n > (int(sz)-4)/x.size {
				return nil, errors.New("端口表行数异常")
			}
			for i := 0; i < n; i++ {
				row := buf[4+i*x.size:]
				length := 4
				if x.family == 23 {
					length = 16
				}
				address := net.IP(row[x.addr : x.addr+length]).String()
				if length == 16 {
					if zone := binary.LittleEndian.Uint32(row[16:]); zone != 0 {
						address += fmt.Sprintf("%%%d", zone)
					}
				}
				pid := int(binary.LittleEndian.Uint32(row[x.pid:]))
				socket := Socket{PortInfo: Port{x.name, address, int(binary.BigEndian.Uint16(row[x.port:])), pid, portName(pid, names)}}
				if x.cls >= 3 {
					stateOff, remoteOff, portOff := 0, 12, 16
					if length == 16 {
						stateOff, remoteOff, portOff = 48, 24, 44
					}
					state := binary.LittleEndian.Uint32(row[stateOff:])
					if view == tcpEstablished && state != 5 {
						continue
					}
					socket.State = tcpState(state)
					if state != 2 {
						socket.Remote = net.IP(row[remoteOff : remoteOff+length]).String()
						socket.RemotePort = int(binary.BigEndian.Uint16(row[portOff:]))
					}
				}
				out = append(out, socket)
			}
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PortInfo.Port != out[j].PortInfo.Port {
			return out[i].PortInfo.Port < out[j].PortInfo.Port
		}
		return out[i].PortInfo.Protocol < out[j].PortInfo.Protocol
	})
	return out, nil
}

func tcpState(v uint32) string {
	names := [...]string{"UNKNOWN", "CLOSED", "LISTEN", "SYN_SENT", "SYN_RCVD", "ESTABLISHED", "FIN_WAIT1", "FIN_WAIT2", "CLOSE_WAIT", "CLOSING", "LAST_ACK", "TIME_WAIT", "DELETE_TCB"}
	if v >= uint32(len(names)) {
		return "UNKNOWN"
	}
	return names[v]
}
