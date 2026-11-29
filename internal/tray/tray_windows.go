// Package tray owns a native notification icon and its hidden message window.
package tray

import (
	"errors"
	"golang.org/x/sys/windows"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

var user = windows.NewLazySystemDLL("user32.dll")
var shell = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconW")
var kernel = windows.NewLazySystemDLL("kernel32.dll")

//go:uintptrescapes
func call(n string, a ...uintptr) uintptr { v, _, _ := user.NewProc(n).Call(a...); return v }

type wc struct {
	Style                              uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
}
type point struct{ X, Y int32 }
type message struct {
	Window  uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Point   point
	Private uint32
}
type iconData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	Guid                windows.GUID
	Balloon             uintptr
}
type Handle struct {
	window  uintptr
	done    chan struct{}
	action  func(int)
	icon    iconData
	restart uint32
}

var windowsByID sync.Map
var windowProc = syscall.NewCallback(proc)

const callback = 0x8001

func proc(w uintptr, msg uint32, wp, lp uintptr) uintptr {
	v, ok := windowsByID.Load(w)
	if ok {
		h := v.(*Handle)
		switch msg {
		case 0x111: // WM_COMMAND from the native popup menu
			if lp == 0 && wp >= 1 && wp <= 3 {
				h.action(int(wp))
			}
			return 0
		case callback:
			switch lp {
			case 0x202:
				h.action(1)
			case 0x205:
				menu := call("CreatePopupMenu")
				if menu == 0 {
					return 0
				}
				defer call("DestroyMenu", menu)
				for i, s := range []string{"显示主界面", "暂停 / 恢复黑匣子", "彻底退出 NetPulse"} {
					label, _ := windows.UTF16PtrFromString(s)
					call("AppendMenuW", menu, 0, uintptr(i+1), uintptr(unsafe.Pointer(label)))
					runtime.KeepAlive(label)
				}
				var p point
				call("GetCursorPos", uintptr(unsafe.Pointer(&p)))
				call("SetForegroundWindow", w)
				call("TrackPopupMenu", menu, 2, uintptr(p.X), uintptr(p.Y), 0, w, 0)
				call("PostMessageW", w, 0, 0, 0)
			}
			return 0
		case 0x8010:
			shell.Call(2, uintptr(unsafe.Pointer(&h.icon)))
			call("DestroyWindow", w)
			return 0
		case 2:
			call("PostQuitMessage", 0)
			return 0
		default:
			if msg == h.restart {
				shell.Call(0, uintptr(unsafe.Pointer(&h.icon)))
				return 0
			}
		}
	}
	return call("DefWindowProcW", w, uintptr(msg), wp, lp)
}
func Start(action func(int)) (*Handle, error) {
	h := &Handle{done: make(chan struct{}), action: action}
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(h.done)
		name, _ := windows.UTF16PtrFromString("NetPulseResidentTray030")
		mod, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
		class := wc{Proc: windowProc, Instance: mod, Name: name}
		if call("RegisterClassW", uintptr(unsafe.Pointer(&class))) == 0 {
			ready <- errors.New("托盘消息窗口注册失败")
			return
		}
		defer call("UnregisterClassW", uintptr(unsafe.Pointer(name)), mod)
		w := call("CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, mod, 0)
		if w == 0 {
			ready <- errors.New("无法创建托盘消息窗口")
			return
		}
		h.window = w
		windowsByID.Store(w, h)
		defer windowsByID.Delete(w)
		restart, _ := windows.UTF16PtrFromString("TaskbarCreated")
		h.restart = uint32(call("RegisterWindowMessageW", uintptr(unsafe.Pointer(restart))))
		h.icon = iconData{Size: uint32(unsafe.Sizeof(iconData{})), Window: w, ID: 1, Flags: 7, Callback: callback, Icon: call("LoadIconW", mod, 1)}
		if h.icon.Icon == 0 {
			h.icon.Icon = call("LoadIconW", 0, 32512)
		}
		tip, _ := windows.UTF16FromString("NetPulse 网脉")
		copy(h.icon.Tip[:], tip)
		ok, _, _ := shell.Call(0, uintptr(unsafe.Pointer(&h.icon)))
		if ok == 0 {
			call("DestroyWindow", w)
			ready <- errors.New("Windows 通知区域不可用")
			return
		}
		ready <- nil
		var m message
		for {
			ret := int32(call("GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
			if ret <= 0 {
				break
			}
			call("TranslateMessage", uintptr(unsafe.Pointer(&m)))
			call("DispatchMessageW", uintptr(unsafe.Pointer(&m)))
		}
		runtime.KeepAlive(name)
	}()
	if err := <-ready; err != nil {
		<-h.done
		return nil, err
	}
	return h, nil
}
func (h *Handle) Close() { call("PostMessageW", h.window, 0x8010, 0, 0); <-h.done }
