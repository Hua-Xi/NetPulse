//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"sync"
)

// Wails publishes its message window after it creates its instance mutex.
// Serialize cold launches until that window and the first WebView are ready.
func startupGate(name string, timeout uint32) (func(), error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, p)
	if err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil, err
	}
	acquired := make(chan error, 1)
	release := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		// Windows mutex ownership belongs to the OS thread, not the Go routine.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(finished)
		defer windows.CloseHandle(h)
		status, e := windows.WaitForSingleObject(h, timeout)
		if e != nil {
			acquired <- e
			return
		}
		switch status {
		case windows.WAIT_OBJECT_0, windows.WAIT_ABANDONED:
		case uint32(windows.WAIT_TIMEOUT):
			acquired <- context.DeadlineExceeded
			return
		default:
			acquired <- fmt.Errorf("等待桌面启动锁返回 %d", status)
			return
		}
		acquired <- nil
		<-release
		_ = windows.ReleaseMutex(h)
	}()
	if e := <-acquired; e != nil {
		<-finished
		return nil, e
	}
	return sync.OnceFunc(func() { close(release); <-finished }), nil
}
