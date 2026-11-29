//go:build !windows

package main

import "runtime"

func (a *App) SupportSystem() string { return runtime.GOOS }
