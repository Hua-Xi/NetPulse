package ai

import (
	"encoding/binary"
	"golang.org/x/sys/windows"
	"net"
	"strings"
	"syscall"
)

// IP_UNICAST_IF takes an IPv4 interface index in network byte order. Its IPv6
// counterpart takes a host-order index. Both socket options have value 31.
func pinInterface(d *net.Dialer, index int) {
	d.Control = func(network, _ string, raw syscall.RawConn) error {
		var setErr error
		err := raw.Control(func(fd uintptr) {
			level, value := windows.IPPROTO_IPV6, index
			if strings.HasSuffix(network, "4") {
				level = windows.IPPROTO_IP
				b := binary.BigEndian.AppendUint32(nil, uint32(index))
				value = int(binary.NativeEndian.Uint32(b))
			}
			setErr = windows.SetsockoptInt(windows.Handle(fd), level, 31, value)
		})
		if err != nil {
			return err
		}
		return setErr
	}
}
