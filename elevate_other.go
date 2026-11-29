//go:build !windows

package main

import "errors"

func launchElevated() error { return errors.New("管理员重启仅适用于 Windows") }
