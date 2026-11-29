//go:build !windows

package traffic

import "errors"

func counters() (map[int]counter, error) {
	return nil, errors.New("本机流量采样需要 Windows IP Helper")
}
