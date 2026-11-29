//go:build !windows

package tray

import "errors"

type Handle struct{}

func Start(func(int)) (*Handle, error) { return nil, errors.New("系统托盘需要 Windows") }
func (*Handle) Close()                 {}
