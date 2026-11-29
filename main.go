//go:build windows

package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	a := NewApp()
	err := wails.Run(&options.App{
		Title: "NetPulse 网脉 · 0.2.0-alpha.1", Width: 1440, Height: 940, MinWidth: 1080, MinHeight: 720,
		BackgroundColour: &options.RGBA{R: 11, G: 17, B: 26, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets}, OnStartup: a.startup, OnShutdown: a.shutdown, Bind: []interface{}{a},
		Windows: &windows.Options{Theme: windows.Dark},
	})
	if err != nil {
		log.Fatal(err)
	}
}
