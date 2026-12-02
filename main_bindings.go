//go:build bindings

package main

import (
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
)

// Generate the same desktop bridge on the build host when cross-compiling.
func main() {
	if err := wails.Run(&options.App{Bind: []interface{}{NewApp()}}); err != nil {
		log.Fatal(err)
	}
}
