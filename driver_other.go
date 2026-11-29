//go:build !windows

package main

import "errors"

func launchInstaller(string) error { return errors.New("本地安装程序仅支持 Windows") }
