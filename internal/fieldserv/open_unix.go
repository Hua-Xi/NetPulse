//go:build !windows

package fieldserv

import (
	"golang.org/x/sys/unix"
	"os"
)

func (r *root) open(name string) (*os.File, error) {
	p, e := parts(name)
	if e != nil {
		return nil, e
	}
	fd, e := unix.Openat(int(r.dir.Fd()), ".", unix.O_DIRECTORY|unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if e != nil {
		return nil, denied
	}
	for _, part := range p {
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		unix.Close(fd)
		if err != nil {
			return nil, denied
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), name), nil
}
