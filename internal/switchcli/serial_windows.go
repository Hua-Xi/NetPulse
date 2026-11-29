//go:build windows

package switchcli

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"io"
	"regexp"
	"sort"
	"sync"
	"unsafe"
)

type dcb struct {
	Length, Baud, Flags                                                        uint32
	Reserved, XonLim, XoffLim                                                  uint16
	ByteSize, Parity, StopBits, XonChar, XoffChar, ErrorChar, EofChar, EvtChar byte
	Reserved1                                                                  uint16
}
type commTimeouts struct{ Interval, ReadMultiplier, ReadConstant, WriteMultiplier, WriteConstant uint32 }

var comName = regexp.MustCompile(`^COM[1-9][0-9]{0,3}$`)

func Ports() ([]string, error) {
	out := []string{}
	k, e := registry.OpenKey(registry.LOCAL_MACHINE, `HARDWARE\DEVICEMAP\SERIALCOMM`, registry.QUERY_VALUE)
	if errors.Is(e, windows.ERROR_FILE_NOT_FOUND) {
		return out, nil
	}
	if e != nil {
		return nil, e
	}
	defer k.Close()
	names, e := k.ReadValueNames(-1)
	if e != nil {
		return nil, e
	}
	for _, n := range names {
		p, _, e := k.GetStringValue(n)
		if e == nil && comName.MatchString(p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

type serialPort struct {
	mu sync.RWMutex
	h  windows.Handle
}

func (p *serialPort) Read(b []byte) (int, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.h == windows.InvalidHandle {
		return 0, io.ErrClosedPipe
	}
	var n uint32
	e := windows.ReadFile(p.h, b, &n, nil)
	return int(n), e
}
func (p *serialPort) Write(b []byte) (int, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.h == windows.InvalidHandle {
		return 0, io.ErrClosedPipe
	}
	var n uint32
	e := windows.WriteFile(p.h, b, &n, nil)
	return int(n), e
}
func (p *serialPort) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	h := p.h
	p.h = windows.InvalidHandle
	return windows.CloseHandle(h)
}
func serial(name string, baud int) (io.ReadWriteCloser, error) {
	if !comName.MatchString(name) || (baud != 9600 && baud != 115200) {
		return nil, errors.New("请选择 COM 端口和 9600 或 115200 波特率")
	}
	name16, e := windows.UTF16PtrFromString(`\\.\` + name)
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(name16, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if e != nil {
		return nil, e
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	d := dcb{Length: uint32(unsafe.Sizeof(dcb{}))}
	setup := func(proc string, ptr unsafe.Pointer) error {
		v, _, err := kernel.NewProc(proc).Call(uintptr(h), uintptr(ptr))
		if v == 0 {
			return fmt.Errorf("%s: %w", proc, err)
		}
		return nil
	}
	if e = setup("GetCommState", unsafe.Pointer(&d)); e == nil {
		d.Baud = uint32(baud)
		d.ByteSize = 8
		d.Flags = 1
		d.Parity = 0
		d.StopBits = 0
		e = setup("SetCommState", unsafe.Pointer(&d))
	}
	if e == nil {
		t := commTimeouts{Interval: 25, ReadConstant: 180, WriteConstant: 1000}
		e = setup("SetCommTimeouts", unsafe.Pointer(&t))
	}
	if e != nil {
		windows.CloseHandle(h)
		return nil, e
	}
	return &serialPort{h: h}, nil
}
