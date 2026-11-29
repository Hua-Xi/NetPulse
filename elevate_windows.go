//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

func launchElevated() error {
	if windows.GetCurrentProcessToken().IsElevated() {
		return errors.New("当前已经是管理员实例")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	args, _ := windows.UTF16PtrFromString("--page=netcard --handoff-from=" + strconv.Itoa(os.Getpid()))
	cwd, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return err
	}
	if err = windows.ShellExecute(0, verb, file, args, cwd, windows.SW_SHOWNORMAL); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("已取消管理员授权，当前窗口仍可使用")
		}
		return fmt.Errorf("未能以管理员身份重启：%w", err)
	}
	return nil
}

// Delay Wails' singleton lookup until the exact original executable has exited.
// A process handle (rather than polling its PID or sleeping) survives PID reuse.
func waitForHandoff(args []string) error {
	for _, arg := range args {
		raw, ok := strings.CutPrefix(arg, "--handoff-from=")
		if !ok {
			continue
		}
		pid, e := strconv.ParseUint(raw, 10, 32)
		if e != nil || pid == 0 || pid == uint64(os.Getpid()) {
			return errors.New("无效的重启进程标识")
		}
		h, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if errors.Is(e, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		if e != nil {
			return e
		}
		defer windows.CloseHandle(h)
		buf := make([]uint16, 32768)
		size := uint32(len(buf))
		if e = windows.QueryFullProcessImageName(h, 0, &buf[0], &size); e != nil {
			if state, waitErr := windows.WaitForSingleObject(h, 0); waitErr == nil && state == windows.WAIT_OBJECT_0 {
				return nil
			}
			return e
		}
		exe, e := os.Executable()
		if e != nil {
			return e
		}
		if !strings.EqualFold(filepath.Clean(windows.UTF16ToString(buf[:size])), filepath.Clean(exe)) {
			return nil
		}
		status, e := windows.WaitForSingleObject(h, 120000)
		if e != nil {
			return e
		}
		if status != windows.WAIT_OBJECT_0 {
			return errors.New("原实例未能在两分钟内完成退出")
		}
		return nil
	}
	return nil
}
