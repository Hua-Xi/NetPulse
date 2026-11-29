//go:build !windows

package switchcli

import (
	"errors"
	"io"
)

func Ports() ([]string, error) { return nil, errors.New("COM 串口需要 Windows") }
func serial(string, int) (io.ReadWriteCloser, error) {
	return nil, errors.New("COM 串口需要 Windows")
}
