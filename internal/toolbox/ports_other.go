//go:build !windows

package toolbox

import (
	"context"
	"errors"
	"os"
)

func LocalPorts(context.Context) ([]Port, error) {
	return nil, errors.New("本机端口表需要 Windows")
}
func LocalHosts() ([]Mapping, error) {
	f, e := os.Open("/etc/hosts")
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return Hosts(f)
}

func ActiveSockets(context.Context) ([]Socket, error) {
	return nil, errors.New("进程连接表需要 Windows")
}

func AllSockets(ctx context.Context) ([]Socket, error) { return ActiveSockets(ctx) }
