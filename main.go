//go:build windows

package main

import (
	"embed"
	"log"
	"netpulse/internal/datadir"
	"os"

	"context"
	"errors"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"sync"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	if err := waitForHandoff(os.Args[1:]); err != nil {
		log.Fatal(err)
	}
	const instanceID = "netpulse-desktop-single-instance"
	release, e := startupGate(instanceID+"-startup", 30000)
	if errors.Is(e, context.DeadlineExceeded) {
		return
	}
	if e != nil {
		log.Fatal(e)
	}
	defer release()
	a := NewApp()
	var once sync.Once
	var windowCtx context.Context
	uiReady := make(chan struct{})
	err := wails.Run(&options.App{
		Title: "NetPulse 网脉 · 1.0.2", Width: 1440, Height: 940, MinWidth: 720, MinHeight: 720,
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: instanceID, OnSecondInstanceLaunch: func(options.SecondInstanceData) { <-uiReady; runtime.WindowShow(windowCtx) }},
		OnBeforeClose:      a.beforeClose,
		OnDomReady: func(ctx context.Context) {
			once.Do(func() { windowCtx = ctx; close(uiReady); release(); a.restoreTray() })
		},
		BackgroundColour: &options.RGBA{R: 11, G: 17, B: 26, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets}, OnStartup: a.startup, OnShutdown: a.shutdown, Bind: []interface{}{a},
		Windows: &windows.Options{Theme: windows.SystemDefault, WebviewUserDataPath: datadir.Current().WebViewDir()},
	})
	if err != nil {
		log.Fatal(err)
	}
}
