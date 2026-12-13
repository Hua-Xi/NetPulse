//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	wailswindows "github.com/wailsapp/wails/v2/pkg/options/windows"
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

// The release uses Wails' error strategy. It shows ContactAdmin before
// the WebView exists, including on machines too old to load the frontend.
func webViewMessages() *wailswindows.Messages {
	return &wailswindows.Messages{
		InstallationRequired: "网脉需要 Microsoft Edge WebView2 运行时。点击确定后开始下载安装，请稍候。",
		UpdateRequired:       "需要更新 Microsoft Edge WebView2 运行时。点击确定后开始下载安装，请稍候。",
		MissingRequirements:  "网脉 · 需要 WebView2",
		Webview2NotInstalled: "未检测到可用的 Microsoft Edge WebView2 运行时",
		Error:                "网脉 · 启动提示",
		FailedToInstall:      "WebView2 运行时安装失败。请使用微软官方的 x64 独立安装程序重试。",
		DownloadPage:         "点击确定打开微软 WebView2 下载页。所需最低版本为 ",
		PressOKToInstall:     "点击确定开始安装。",
		ContactAdmin:         "未检测到可用的 Microsoft Edge WebView2 运行时。\n请安装或更新此组件，然后重新打开网脉。\n\n现场没网时，可在联网电脑上从微软官网下载\nWebView2 的 Evergreen 独立安装程序（x64），\n复制到这台电脑安装。",
		InvalidFixedWebview2: "指定的 WebView2 运行时不可用，请核对版本和路径。",
		WebView2ProcessCrash: "显示网脉界面的 WebView2 意外退出了。请重新打开网脉。如反复出现，请修复或更新 Microsoft Edge WebView2 运行时。",
	}
}
